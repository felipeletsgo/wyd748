package main

import (
	"fmt"
	"time"
)

// useGameTimezone makes the configured game timezone the process timezone.
// Daily and weekly rules, and every date that a player reads, then use the
// same clock on any host. Instants in storage and on the wire do not change.
func useGameTimezone(name string) error {
	location, err := time.LoadLocation(name)
	if err != nil {
		return fmt.Errorf("guild_wars_timezone: %w", err)
	}
	time.Local = location
	return nil
}
