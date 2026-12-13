// Command deal-radar finds the best product offer from partner APIs.
package main

import (
	"context"
	"os"
	"os/signal"

	"dealradar/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
