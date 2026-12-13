// Command go-slop-metrics measures verbosity and structural erosion in Go source.
package main

import (
	"fmt"
	"os"

	"github.com/swills/go-slop-metrics/internal/cli"
)

func main() {
	err := cli.Run(os.Args[1:], os.Stdout)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}
}
