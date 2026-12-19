// Package cli разбирает аргументы и запускает проверку товаров
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type options struct {
	all         bool
	outputPath  string
	format      string
	configPath  string
	productID   string
	historyPath string
	notifyPath  string
}

func parseFlags(args []string, output io.Writer) (options, error) {
	flags := flag.NewFlagSet("deal-radar", flag.ContinueOnError)
	flags.SetOutput(output)
	all := flags.Bool("all", false, "check all configured products")
	outputPath := flags.String("output", "", "write report to a new file")
	format := flags.String("format", "text", "report format: text, markdown or json")
	configPath := flags.String("config", "", "path to JSON configuration")
	productID := flags.String("product", "", "product ID to check")
	historyPath := flags.String("history-file", "", "path to price history")
	notifyPath := flags.String("notify-file", "", "append price alerts to this file")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if *configPath == "" {
		return options{}, fmt.Errorf("--config is required")
	}
	var emptyFlag string
	flags.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			emptyFlag = f.Name
		}
	})
	if emptyFlag != "" {
		return options{}, fmt.Errorf("--%s cannot be empty", emptyFlag)
	}
	if *all == (*productID != "") {
		return options{}, fmt.Errorf("specify exactly one of --product or --all")
	}
	if *historyPath == "" {
		*historyPath = filepath.Join(filepath.Dir(*configPath), "history.jsonl")
	}
	if *format != "text" && *format != "markdown" && *format != "json" {
		return options{}, fmt.Errorf("unknown report format %q", *format)
	}
	if err := distinctPaths(*configPath, *historyPath, *notifyPath, *outputPath); err != nil {
		return options{}, err
	}
	if *outputPath != "" {
		if _, err := os.Lstat(*outputPath); err == nil {
			return options{}, fmt.Errorf("output already exists: %s", *outputPath)
		} else if !errors.Is(err, os.ErrNotExist) {
			return options{}, fmt.Errorf("check output: %w", err)
		}
		dir := filepath.Dir(*outputPath)
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return options{}, fmt.Errorf("invalid output directory: %s", dir)
		}
	}
	return options{
		format: *format, configPath: *configPath, productID: *productID, all: *all,
		historyPath: *historyPath, notifyPath: *notifyPath, outputPath: *outputPath,
	}, nil
}

func distinctPaths(paths ...string) error {
	seen := make(map[string]bool)
	var files []os.FileInfo
	for _, path := range paths {
		if path == "" {
			continue
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if parent, resolveErr := filepath.EvalSymlinks(filepath.Dir(absolute)); resolveErr == nil {
			absolute = filepath.Join(parent, filepath.Base(absolute))
		}
		if seen[absolute] {
			return fmt.Errorf("conflicting file path: %s", path)
		}
		seen[absolute] = true
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		for _, other := range files {
			if os.SameFile(info, other) {
				return fmt.Errorf("conflicting file path: %s", path)
			}
		}
		files = append(files, info)
	}
	return nil
}
