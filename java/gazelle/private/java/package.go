package java

import (
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/sorted_multiset"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/sorted_set"
	"github.com/bazel-contrib/rules_jvm/java/gazelle/private/types"
)

type Package struct {
	Name types.PackageName

	ImportedClasses                        *sorted_set.SortedSet[types.ClassName]
	ExportedClasses                        *sorted_set.SortedSet[types.ClassName]
	InternalClasses                        *sorted_set.SortedSet[types.ClassName]
	DeclaredClasses                        *sorted_set.SortedSet[types.ClassName]
	ImportedPackagesWithoutSpecificClasses *sorted_set.SortedSet[types.PackageName]
	Mains                                  *sorted_set.SortedSet[types.ClassName]

	// Especially useful for module mode
	Files       *sorted_set.SortedSet[string]
	TestPackage bool

	PerClassMetadata map[string]PerClassMetadata
}

func (p *Package) AllAnnotations() *sorted_set.SortedSet[types.ClassName] {
	annotations := sorted_set.NewSortedSetFn(nil, types.ClassNameLess)
	for _, pcm := range p.PerClassMetadata {
		annotations.AddAll(pcm.AnnotationClassNames)
		for _, method := range pcm.MethodAnnotationClassNames.Keys() {
			annotations.AddAll(pcm.MethodAnnotationClassNames.Values(method))
		}
		for _, field := range pcm.FieldAnnotationClassNames.Keys() {
			annotations.AddAll(pcm.FieldAnnotationClassNames.Values(field))
		}
	}
	return annotations
}

type PerClassMetadata struct {
	AnnotationClassNames       *sorted_set.SortedSet[types.ClassName]
	MethodAnnotationClassNames *sorted_multiset.SortedMultiSet[string, types.ClassName]
	FieldAnnotationClassNames  *sorted_multiset.SortedMultiSet[string, types.ClassName]
}

// MergePackages combines packages parsed from disjoint sets of files of one directory into the
// package that parsing all of the files at once would have produced. Name and TestPackage are
// taken from the first package.
func MergePackages(pkgs []*Package) *Package {
	merged := &Package{
		Name:                                   pkgs[0].Name,
		TestPackage:                            pkgs[0].TestPackage,
		ImportedClasses:                        sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		ExportedClasses:                        sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		InternalClasses:                        sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		DeclaredClasses:                        sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		ImportedPackagesWithoutSpecificClasses: sorted_set.NewSortedSetFn([]types.PackageName{}, types.PackageNameLess),
		Mains:                                  sorted_set.NewSortedSetFn([]types.ClassName{}, types.ClassNameLess),
		Files:                                  sorted_set.NewSortedSet([]string{}),
		PerClassMetadata:                       make(map[string]PerClassMetadata),
	}
	for _, pkg := range pkgs {
		merged.ImportedClasses.AddAll(pkg.ImportedClasses)
		merged.ExportedClasses.AddAll(pkg.ExportedClasses)
		merged.InternalClasses.AddAll(pkg.InternalClasses)
		merged.DeclaredClasses.AddAll(pkg.DeclaredClasses)
		merged.ImportedPackagesWithoutSpecificClasses.AddAll(pkg.ImportedPackagesWithoutSpecificClasses)
		merged.Mains.AddAll(pkg.Mains)
		merged.Files.AddAll(pkg.Files)
		for class, metadata := range pkg.PerClassMetadata {
			merged.PerClassMetadata[class] = metadata
		}
	}
	return merged
}
