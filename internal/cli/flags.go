// Package cli разбирает аргументы и запускает проверку товаров
package cli

import (
	"flag"
	"fmt"
	"io"
)

type options struct {
	configPath string
	productID  string
}

func parseFlags(args []string, output io.Writer) (options, error) {
	flags := flag.NewFlagSet("deal-radar", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "path to JSON configuration")
	productID := flags.String("product", "", "product ID to check")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if *configPath == "" || *productID == "" {
		return options{}, fmt.Errorf("--config and --product are required")
	}
	return options{configPath: *configPath, productID: *productID}, nil
}
