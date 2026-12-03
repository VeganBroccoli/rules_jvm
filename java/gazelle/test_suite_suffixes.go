package gazelle

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bazel-contrib/rules_jvm/java/gazelle/javaconfig"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/java"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/javaparser"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/sorted_set"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/types"
	"github.com/bazelbuild/bazel-gazelle/language"
	"github.com/bazelbuild/bazel-gazelle/rule"
)

// testSuiteSplitParse is a test package parsed one source group at a time, so that each
// java_test_suite split, and the shared helper library, sees only the imports of its own
// sources. The groups are the helpers (sources that are not test files) and one group per
// suite: the default suite under "" and each configured split under its name.
type testSuiteSplitParse struct {
	helpers *java.Package
	suites  map[string]*java.Package
}

// splitsTestSuites reports whether the test sources of the package at rel are generated as
// one java_test_suite per configured split rather than as a single suite.
func splitsTestSuites(cfg *javaconfig.Config, rel string) bool {
	return cfg.TestMode() == "suite" && len(cfg.TestSuiteSplits()) > 0 && java.IsTestPackage(rel)
}

// testSuiteSplitName returns the name of the split a test file belongs to, or "" for the
// default suite.
func testSuiteSplitName(cfg *javaconfig.Config, basename string) string {
	if split, ok := cfg.TestSuiteSplitFor(basename); ok {
		return split.Name
	}
	return ""
}

// parseTestSuiteSplits parses the sources of a test package group by group. It returns the
// groups along with the whole package, which is their union and serves wherever the split
// does not matter. files must not be empty.
func (l javaLang) parseTestSuiteSplits(ctx context.Context, cfg *javaconfig.Config, rel string, files []string) (*java.Package, *testSuiteSplitParse, error) {
	var helpers []string
	suites := make(map[string][]string)
	for _, f := range files {
		basename := filepath.Base(f)
		if !cfg.IsJavaTestFile(basename) {
			helpers = append(helpers, f)
			continue
		}
		name := testSuiteSplitName(cfg, basename)
		suites[name] = append(suites[name], f)
	}

	parse := &testSuiteSplitParse{suites: make(map[string]*java.Package, len(suites))}
	var parsed []*java.Package
	parseGroup := func(group []string) (*java.Package, error) {
		sort.Strings(group)
		pkg, err := l.parser.ParsePackage(ctx, &javaparser.ParsePackageRequest{Rel: rel, Files: group})
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, pkg)
		return pkg, nil
	}

	if len(helpers) > 0 {
		pkg, err := parseGroup(helpers)
		if err != nil {
			return nil, nil, err
		}
		parse.helpers = pkg
	}
	for _, name := range sortedKeys(suites) {
		pkg, err := parseGroup(suites[name])
		if err != nil {
			return nil, nil, err
		}
		parse.suites[name] = pkg
	}
	return java.MergePackages(parsed), parse, nil
}

// testSuiteSplitParses returns the split parses the test targets generated at rel are built
// from, keyed by the package they came from: the package itself, or, at a module root, every
// test package below it. It is empty when the suites generated at rel are not split.
func (l javaLang) testSuiteSplitParses(cfg *javaconfig.Config, rel string, aggregateAtRoot bool, own *testSuiteSplitParse) map[string]*testSuiteSplitParse {
	parses := make(map[string]*testSuiteSplitParse)
	if cfg.TestMode() != "suite" || len(cfg.TestSuiteSplits()) == 0 {
		return parses
	}
	if !aggregateAtRoot {
		if own != nil {
			parses[rel] = own
		}
		return parses
	}
	for mRel, parse := range l.testSuiteSplitCache {
		if isUnderRel(mRel, rel) {
			parses[mRel] = parse
		}
	}
	return parses
}

// testSourceGroup accumulates the sources of one suite, or of the helpers, across the packages
// they were parsed from.
type testSourceGroup struct {
	files           *sorted_set.SortedSet[javaFile]
	packages        *sorted_set.SortedSet[types.PackageName]
	imports         *sorted_set.SortedSet[types.PackageName]
	importedClasses *sorted_set.SortedSet[types.ClassName]
	declaredClasses *sorted_set.SortedSet[types.ClassName]
}

func newTestSourceGroup() *testSourceGroup {
	return &testSourceGroup{
		files:           sorted_set.NewSortedSetFn([]javaFile{}, javaFileLess),
		packages:        sorted_set.NewSortedSetFn([]types.PackageName{}, types.PackageNameLess),
		imports:         sorted_set.NewSortedSetFn([]types.PackageName{}, types.PackageNameLess),
		importedClasses: sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		declaredClasses: sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
	}
}

// add folds in one package's parse of this group's sources. Only the group's own classes are
// local: a reference to a helper, or to a same-package production class, stays in the imports
// so that the resolver adds the target providing it.
func (g *testSourceGroup) add(cfg *javaconfig.Config, rel string, pkg *java.Package, annotationProcessorClasses *sorted_set.SortedSet[types.ClassName]) {
	files := pkg.Files.SortedSlice()
	for _, f := range files {
		jf := javaFile{pathRelativeToBazelWorkspaceRoot: filepath.Join(rel, f), pkg: pkg.Name}
		g.files.Add(jf)
		// As for production libraries, every file declares its class: this also covers
		// package-info.java, which the parser reports no class for.
		g.declaredClasses.Add(*jf.ClassName())
	}
	g.packages.Add(pkg.Name)
	g.declaredClasses.AddAll(pkg.DeclaredClasses)
	addNonLocalImportsAndExports(g.imports, g.importedClasses, nil, nil, pkg.ImportedClasses, pkg.ImportedPackagesWithoutSpecificClasses, pkg.ExportedClasses, pkg.Name, localOuterClassNames(files))
	addAnnotationProcessorClassesAndExtraImports(cfg, pkg, annotationProcessorClasses, g.imports, g.importedClasses, g.imports, g.importedClasses)
}

// paths returns the group's files relative to the workspace root.
func (g *testSourceGroup) paths() []string {
	paths := make([]string, 0, g.files.Len())
	for _, f := range g.files.SortedSlice() {
		paths = append(paths, f.pathRelativeToBazelWorkspaceRoot)
	}
	return paths
}

// srcs returns the group's files as the srcs of a rule in the package at rel, leaving out the
// files that are generated as tests of their own.
func (g *testSourceGroup) srcs(rel string, exclude map[javaFile]separateJavaTestReasons) []string {
	srcs := make([]string, 0, g.files.Len())
	for _, f := range g.files.SortedSlice() {
		if _, ok := exclude[f]; ok {
			continue
		}
		srcs = append(srcs, strings.TrimPrefix(filepath.ToSlash(f.pathRelativeToBazelWorkspaceRoot), rel+"/"))
	}
	sort.Strings(srcs)
	return srcs
}

// generateTestSuiteSplits emits the test targets of a package whose suites are split: a
// java_test_suite per configured split that has test files, the default suite for the
// remaining test files, and a testonly library compiling the helper classes once for all of
// them. Each target depends only on what its own sources reference. That includes the
// helpers, which the resolver finds like any other same-package class, so a suite whose tests
// use no helper does not depend on the helper library. Suites and a helper library without
// sources are reported empty so that stale ones are removed.
func (l javaLang) generateTestSuiteSplits(args language.GenerateArgs, cfg *javaconfig.Config, aggregateAtRoot bool, parses map[string]*testSuiteSplitParse, javaLibraryKind string, separateTestJavaFiles map[javaFile]separateJavaTestReasons, annotationProcessorClasses *sorted_set.SortedSet[types.ClassName], testResourcesDirectRefs []string, testResourcesRuntimeDep string, res *language.GenerateResult) {
	helpers := newTestSourceGroup()
	suites := make(map[string]*testSourceGroup)
	for _, rel := range sortedKeys(parses) {
		parse := parses[rel]
		if parse.helpers != nil {
			helpers.add(cfg, rel, parse.helpers, annotationProcessorClasses)
		}
		for _, name := range sortedKeys(parse.suites) {
			group, ok := suites[name]
			if !ok {
				group = newTestSourceGroup()
				suites[name] = group
			}
			group.add(cfg, rel, parse.suites[name], annotationProcessorClasses)
		}
	}

	// Every target depends on the package-info.java of its package when another target compiles
	// it (see withPackageInfoImports). A package-info.java among the test sources lands in the
	// helper library, which every suite of the directory then shares.
	allFiles := helpers.files.Clone()
	for _, group := range suites {
		allFiles.AddAll(group.files)
	}
	helpers.importedClasses = withPackageInfoImports(helpers.importedClasses, allFiles)
	for _, group := range suites {
		group.importedClasses = withPackageInfoImports(group.importedClasses, allFiles)
	}

	suiteName := cfg.MapTestSuiteName(filepath.Base(args.Rel), aggregateAtRoot)
	// The label the java_test_suite macro gives the helper library it builds from a suite's
	// non-test sources, so existing references keep working when a suite is split.
	helperLibName := testHelperLibname(suiteName)
	if helpers.files.Len() > 0 {
		// As in test mode "file", the helper library gets no resources: they belong to the tests.
		l.generateJavaLibrary(generateJavaLibraryArgs{
			File:                 args.File,
			Rel:                  args.Rel,
			LibraryKind:          javaLibraryKind,
			Result:               res,
			Config:               cfg,
			Name:                 helperLibName,
			Srcs:                 helpers.paths(),
			Packages:             helpers.packages,
			Imports:              helpers.imports,
			ImportedClasses:      helpers.importedClasses,
			Exports:              sorted_set.NewSortedSetFn([]types.PackageName{}, types.PackageNameLess),
			ExportedClasses:      helpers.declaredClasses,
			AnnotationProcessors: annotationProcessorClasses,
			TestOnly:             true,
		})
	} else {
		res.Empty = append(res.Empty, rule.NewRule(javaLibraryKind, helperLibName))
	}

	names := []string{""}
	for _, split := range cfg.TestSuiteSplits() {
		names = append(names, split.Name)
	}
	for _, name := range names {
		target := suiteName
		if name != "" {
			target = name
		}
		group := suites[name]
		var srcs []string
		if group != nil {
			srcs = group.srcs(args.Rel, separateTestJavaFiles)
		}
		if len(srcs) == 0 {
			res.Empty = append(res.Empty, rule.NewRule("java_test_suite", target))
			continue
		}
		l.generateJavaTestSuite(
			args.File,
			target,
			srcs,
			group.packages,
			cfg.MavenRepositoryName(),
			group.imports,
			group.importedClasses,
			annotationProcessorClasses,
			cfg.GetCustomJavaTestFileSuffixes(),
			false,
			testResourcesDirectRefs,
			testResourcesRuntimeDep,
			res,
		)
	}

	separate := sorted_set.NewSortedSetFn([]javaFile{}, javaFileLess)
	for src := range separateTestJavaFiles {
		separate.Add(src)
	}
	for _, src := range separate.SortedSlice() {
		group := suites[testSuiteSplitName(cfg, filepath.Base(src.pathRelativeToBazelWorkspaceRoot))]
		if group == nil {
			continue
		}
		reasons := separateTestJavaFiles[src]
		l.generateJavaTest(args.File, args.Rel, cfg.MavenRepositoryName(), src, aggregateAtRoot, group.imports, group.importedClasses, annotationProcessorClasses, nil, testResourcesDirectRefs, testResourcesRuntimeDep, reasons.wrapper, reasons.attributes, res)
	}
}

// localOuterClassNames returns the outer class names that the given source files, named
// relative to their package, are assumed to declare: the file name without its extension and,
// for Kotlin, the <File>Kt facade class holding its top-level declarations.
func localOuterClassNames(files []string) *sorted_set.SortedSet[string] {
	names := sorted_set.NewSortedSet([]string{})
	for _, filename := range files {
		if strings.HasSuffix(filename, ".kt") {
			withoutExtension := strings.TrimSuffix(filename, ".kt")
			names.Add(withoutExtension)
			names.Add(withoutExtension + "Kt")
		} else {
			names.Add(strings.TrimSuffix(filename, ".java"))
		}
	}
	return names
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
