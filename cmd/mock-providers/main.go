// Command mock-providers запускает локальные HTTP-источники предложений
package main

import (
	"context"
	"dealradar/internal/mockprovider"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
)

const defaultAddress = "127.0.0.1:8000"

// main связывает параметры запуска, обработчик и жизненный цикл сервера
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := runCommand(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

func runCommand(ctx context.Context, args []string, stderr io.Writer) int {
	address, err := parseAddress(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", address)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "listen on %s: %v\n", address, err)
		return 1
	}
	_, _ = fmt.Fprintf(stderr, "mock provider listening on %s\n", listener.Addr())
	if err := run(ctx, listener, mockprovider.NewHandler()); err != nil {
		_, _ = fmt.Fprintf(stderr, "mock provider server: %v\n", err)
		return 1
	}
	return 0
}

func parseAddress(args []string, stderr io.Writer) (string, error) {
	flags := flag.NewFlagSet("mock-providers", flag.ContinueOnError)
	flags.SetOutput(stderr)
	address := flags.String("addr", defaultAddress, "address to listen on")
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		err := fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
		_, _ = fmt.Fprintln(stderr, err)
		return "", err
	}
	return *address, nil
}
