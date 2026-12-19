// Package cli разбирает аргументы и запускает проверку товаров
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type options struct {
	configPath  string
	productID   string
	historyPath string
	notifyPath  string
}

func parseFlags(args []string, output io.Writer) (options, error) {
	flags := flag.NewFlagSet("deal-radar", flag.ContinueOnError)
	flags.SetOutput(output)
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
	if *configPath == "" || *productID == "" {
		return options{}, fmt.Errorf("--config and --product are required")
	}
	if *historyPath == "" {
		*historyPath = filepath.Join(filepath.Dir(*configPath), "history.jsonl")
	}
	if err := distinctPaths(*configPath, *historyPath, *notifyPath); err != nil {
		return options{}, err
	}
	return options{configPath: *configPath, productID: *productID, historyPath: *historyPath, notifyPath: *notifyPath}, nil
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
