package com.example.lib;

import com.example.db.Database;
import org.junit.Test;

// Split off into the integration_tests suite. Uses neither the helper nor the same-package
// production class, so it depends on neither.
public class LibIntegrationTest {
  @Test
  public void usesDatabase() {
    new Database();
  }
}
