package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/store"
)

func main() {
	account := flag.String("account", "", "account that owns the legacy seal")
	seal := flag.Uint("seal", 0, "legacy seal ID")
	apply := flag.String("apply", "", "apply only the matching preview digest")
	flag.Parse()
	url := os.Getenv("WYD_REPAIR_DATABASE_URL")
	if strings.TrimSpace(*account) == "" || *seal == 0 || *seal > math.MaxUint16 || url == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Set WYD_REPAIR_DATABASE_URL and specify -account and -seal.")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot connect to the repair database.")
		os.Exit(1)
	}
	result, err := store.RecoverLegacySeal(ctx, conn, *account, uint16(*seal), *apply)
	conn.Close(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("items=%d gold=%d applied=%t digest=%s\n", result.Items, result.Gold, *apply != "", result.Digest)
}
