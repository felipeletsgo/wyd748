package main

import "testing"

func TestSchemaUpgradeFrom(t *testing.T) {
	for value, want := range map[string]int{"": 0, "22": 22} {
		if got, err := schemaUpgradeFrom(value); err != nil || got != want {
			t.Errorf("%q = %d, %v", value, got, err)
		}
	}
	for _, value := range []string{"0", "-1", "v22", "latest", " 22"} {
		if _, err := schemaUpgradeFrom(value); err == nil {
			t.Errorf("%q was accepted", value)
		}
	}
}
