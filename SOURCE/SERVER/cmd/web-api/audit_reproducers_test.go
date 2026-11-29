package main

import (
	"strings"
	"testing"
)

func TestAuditReproducerWebAPIRunIgnoresAdminAccessPINEnvWithoutLiteralPIN(t *testing.T) {
	const validStaff = `{"operator":{"capabilities":["server.status"]}}`
	configPath, staffPath := writeWebAPITestInputs(t, "admin_access_pin_env=WYD_TEST_PIN\n", validStaff)
	t.Setenv("WYD_TEST_PIN", "001234")
	t.Setenv("WYD_WEB_DATABASE_URL", "")

	err := runWebAPITest(t, configPath, staffPath)
	if err == nil || !strings.Contains(err.Error(), "WYD_WEB_DATABASE_URL is required") {
		t.Fatalf("expected startup to resolve admin_access_pin_env and reach WYD_WEB_DATABASE_URL validation, got %v", err)
	}
}
