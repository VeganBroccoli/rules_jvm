package com.example.mod;

import org.junit.Test;

public class AppIntegrationTest {
  @Test
  public void usesProductionOnly() {
    App.answer();
  }
}
