package com.example.lib;

import org.junit.Test;

// References nothing from com.example.lib, but shares the package with //lib:production, which
// compiles the package's package-info.java. The resolve directive for the package names that
// target, so the suite depends on it.
public class LibTest {
  @Test
  public void passes() {}
}
