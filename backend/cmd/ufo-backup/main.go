// Command ufo-backup is the application entry point.
package main

import (
	"fmt"
	"os"
)

// main handles the process exit code; all work lives in run.
func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ufo-backup: %v\n", err)
		os.Exit(1)
	}
}

// run executes the application and returns any error to the caller.
func run() error {
	return nil
}
