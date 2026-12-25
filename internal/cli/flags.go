// Package cli разбирает аргументы и запускает проверку товаров
package cli

import (
	"dealradar/internal/httpclient"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type options struct {
	all           bool
	outputPath    string
	format        string
	configPath    string
	productID     string
	historyPath   string
	notifyPath    string
	webhook       string
	period        time.Duration
	interval      time.Duration
	listen        string
	cacheTTL      time.Duration
	monitor       time.Duration
	minDrop       int64
	breakerErrors int
	breakerPause  time.Duration
}

func parseFlags(args []string, output io.Writer) (options, error) {
	flags := flag.NewFlagSet("deal-radar", flag.ContinueOnError)
	flags.SetOutput(output)
	all := flags.Bool("all", false, "check all configured products")
	listen := flags.String("listen", "", "serve POST /check on a loopback IP:port")
	cacheTTL := flags.Duration("cache-ttl", 0, "cache successful provider responses in server mode")
	outputPath := flags.String("output", "", "write report to a new file")
	format := flags.String("format", "text", "report format: text, markdown, html or json")
	period := flags.Duration("period", 0, "price trend window, e.g. 168h")
	interval := flags.Duration("min-interval", 0, "minimum time between requests to one provider")
	monitor := flags.Duration("monitor", 0, "delay between checks, e.g. 5m")
	minDrop := flags.Int64("min-drop", 1, "minimum price drop in minor units during monitoring")
	breakerErrors := flags.Int("breaker-errors", 0, "consecutive temporary failures before pausing a provider")
	breakerPause := flags.Duration("breaker-pause", 30*time.Second, "pause before a probe request")
	webhook := flags.String("webhook-url", "", "send alerts to a local HTTP endpoint")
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
	formatSet := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "format" {
			formatSet = true
		}
		if f.Value.String() == "" {
			emptyFlag = f.Name
		}
	})
	if emptyFlag != "" {
		return options{}, fmt.Errorf("--%s cannot be empty", emptyFlag)
	}
	if *listen != "" {
		addr, err := netip.ParseAddrPort(*listen)
		if err != nil || !addr.Addr().IsLoopback() {
			return options{}, fmt.Errorf("--listen requires a loopback IP:port")
		}
		if *all || *productID != "" || *outputPath != "" || (formatSet && *format != "json") {
			return options{}, fmt.Errorf("server mode selects products per request and returns JSON")
		}
	} else if *all == (*productID != "") {
		return options{}, fmt.Errorf("specify exactly one of --product or --all")
	}
	if *cacheTTL < 0 || (*cacheTTL > 0 && *listen == "") {
		return options{}, fmt.Errorf("--cache-ttl requires --listen and a non-negative duration")
	}
	if *breakerErrors < 0 || *breakerPause <= 0 {
		return options{}, fmt.Errorf("breaker-errors must be non-negative and breaker-pause positive")
	}
	if *monitor < 0 || *minDrop < 1 || (*monitor == 0 && *minDrop != 1) {
		return options{}, fmt.Errorf("use --monitor with a positive interval and --min-drop of at least 1")
	}
	if *monitor > 0 && (*listen != "" || *outputPath != "") {
		return options{}, fmt.Errorf("--monitor writes to stdout and cannot be combined with --listen or --output")
	}
	if *historyPath == "" {
		*historyPath = filepath.Join(filepath.Dir(*configPath), "history.jsonl")
	}
	if *period < 0 || *interval < 0 {
		return options{}, fmt.Errorf("period and min-interval must be non-negative")
	}
	if *webhook != "" {
		u, err := url.Parse(*webhook)
		if err != nil || u.Scheme != "http" || u.User != nil || u.Fragment != "" || !httpclient.ValidPort(u) {
			return options{}, fmt.Errorf("invalid HTTP webhook URL")
		}
		ip, parseErr := netip.ParseAddr(u.Hostname())
		if parseErr != nil || !ip.IsLoopback() {
			return options{}, fmt.Errorf("webhook requires a loopback IP")
		}
	}
	if *format != "text" && *format != "markdown" && *format != "json" && *format != "html" {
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
		webhook: *webhook, period: *period, interval: *interval,
		listen: *listen, cacheTTL: *cacheTTL,
		monitor: *monitor, minDrop: *minDrop, breakerErrors: *breakerErrors, breakerPause: *breakerPause,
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
