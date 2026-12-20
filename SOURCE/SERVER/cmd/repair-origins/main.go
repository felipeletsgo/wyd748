package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/store"
)

func main() {
	names := flag.String("accounts", "", "comma-separated account names, up to 64")
	apply := flag.String("apply", "", "apply only the matching preview digest")
	flag.Parse()
	url := os.Getenv("WYD_REPAIR_DATABASE_URL")
	if *names == "" || url == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "Set WYD_REPAIR_DATABASE_URL and specify -accounts.")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot connect to the repair database.")
		os.Exit(1)
	}
	result, err := store.RepairArchOrigins(ctx, conn, strings.Split(*names, ","), *apply)
	conn.Close(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("changed_accounts=%d applied=%t digest=%s\n", result.Changed, *apply != "", result.Digest)
}
