package workspace.com.gazelle.java.javaparser.generators;

import java.util.function.Supplier;

// No imports for the same-package classes: they are only reached through static members, so
// the static field access and the method references are the only evidence that they are used.
public class StaticMemberAccess {
  private static final String VALUE = SamePackageConstants.VALUE;
  private final Supplier<Object> factory = SamePackageFactory::create;
  private final Supplier<Object> constructor = SamePackageProduct::new;

  // Receivers that are not types must not be recorded: a local constant, `this`, and a
  // java.lang class.
  private final int length = VALUE.length();
  private final Supplier<String> self = this::toString;
  private final Object out = System.out;
}
