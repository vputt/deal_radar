package main

import (
	"bytes"
	"errors"
	"flag"
	"net"
	"strings"
	"testing"
)

func TestAddressFlag(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "default", want: defaultAddress},
		{name: "custom", args: []string{"--addr", "127.0.0.1:9001"}, want: "127.0.0.1:9001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			address, err := parseAddress(tc.args, &output)
			if err != nil || address != tc.want || output.Len() != 0 {
				t.Fatalf("address=%q, output=%q, err=%v", address, output.String(), err)
			}
		})
	}
}

func TestAddressFlagErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		wantText string
	}{
		{name: "unknown flag", args: []string{"--missing"}, wantText: "flag provided but not defined"},
		{name: "positional argument", args: []string{"extra"}, wantText: "unexpected positional arguments"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			address, err := parseAddress(tc.args, &output)
			if err == nil || address != "" || !strings.Contains(output.String(), tc.wantText) {
				t.Fatalf("address=%q, output=%q, err=%v", address, output.String(), err)
			}
			if code := runCommand(t.Context(), tc.args, &bytes.Buffer{}); code != 2 {
				t.Fatalf("unexpected exit code: %d", code)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	var output bytes.Buffer
	_, err := parseAddress([]string{"--help"}, &output)
	if !errors.Is(err, flag.ErrHelp) || !strings.Contains(output.String(), "addr") {
		t.Fatalf("output=%q, err=%v", output.String(), err)
	}
	if code := runCommand(t.Context(), []string{"--help"}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("unexpected exit code: %d", code)
	}
}

func TestBindError(t *testing.T) {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	}()

	var output bytes.Buffer
	address := listener.Addr().String()
	code := runCommand(t.Context(), []string{"--addr", address}, &output)
	if code != 1 || !strings.Contains(output.String(), "listen on "+address) {
		t.Fatalf("code=%d, output=%q", code, output.String())
	}
}
