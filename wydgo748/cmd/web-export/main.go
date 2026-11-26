package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"wydgo/internal/webcatalog"
)

var exitProcess = os.Exit

func main() {
	exitProcess(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("web-export", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("data-dir", "data", "Authoritative game tables directory")
	output := flags.String("output", "", "Public JSON output file (required)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *output == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "web-export requires -output and accepts no positional arguments")
		return 2
	}
	if err := webcatalog.Write(*dir, *output); err != nil {
		fmt.Fprintln(stderr, "Catalog export failed:", err)
		return 1
	}
	fmt.Fprintln(stdout, "Public catalog exported:", *output)
	return 0
}
