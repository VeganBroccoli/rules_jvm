package com.example.lib;

import org.junit.Test;

// Default suite. Uses the helper and a same-package production class, neither of which needs
// an import, so both dependencies come from the references in the source.
public class LibTest {
  @Test
  public void usesHelperAndProduction() {
    Production production = TestHelper.production();
    production.toString();
  }
}
