package com.example.app;

import com.example.lib.TestHelper;
import org.junit.Test;

// A test in another package reaches the helper through the shared helper library.
public class AppTest {
  @Test
  public void usesHelper() {
    TestHelper.production();
  }
}
