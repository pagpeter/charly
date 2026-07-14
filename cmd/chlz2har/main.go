// chlz2har converts a Charles Proxy .chlz session file to HAR format.
//
// Usage: chlz2har input.chlz [output.har]
//
// If no output file is given, writes to stdout.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/pagpeter/charly"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: chlz2har input.chlz [output.har]\n")
		os.Exit(1)
	}

	session, err := charly.OpenFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	har := session.ToHAR()

	enc := json.NewEncoder(os.Stdout)
	if len(os.Args) >= 3 {
		f, err := os.Create(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		enc = json.NewEncoder(f)
	}

	enc.SetIndent("", "  ")
	if err := enc.Encode(har); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
