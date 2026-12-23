package main

import (
	"fmt"
	"strconv"
)

// schemaUpgradeEnv names the installed schema version that the operator backed
// up and permits this server to upgrade. The value has no effect afterwards.
const schemaUpgradeEnv = "WYD_DATABASE_UPGRADE_FROM"

func schemaUpgradeFrom(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	version, err := strconv.Atoi(value)
	if err != nil || version < 1 {
		return 0, fmt.Errorf("%s must be an installed schema version", schemaUpgradeEnv)
	}
	return version, nil
}
