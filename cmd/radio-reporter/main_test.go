package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/variablenix/GoBot/internal/radiopresence"
)

func TestReceiverBindsReportsToAnOperatorSelectedAccount(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "presence")
	args := []string{"receive", "--dir", dir, "--network", "ouch", "--account", "listener"}
	env := func(string) string { return "" }
	if err := run(args, strings.NewReader(`{"playing":true,"station":"Example Jazz"}`+"\n"), io.Discard, io.Discard, env); err != nil {
		t.Fatal(err)
	}
	scope, _ := radiopresence.AccountScope("ouch", "listener")
	if report, ok, err := radiopresence.Read(dir, scope, time.Now()); !ok || err != nil || report.Station != "Example Jazz" {
		t.Fatalf("received report=%+v ok=%t err=%v", report, ok, err)
	}
	fake := strings.NewReader(`{"playing":true,"station":"Other Station","account":"other"}` + "\n")
	if err := run(args, fake, io.Discard, io.Discard, env); err == nil {
		t.Fatal("receiver accepted a client-selected account")
	}
	if err := run(args, strings.NewReader(`{"playing":false}`+"\n"), io.Discard, io.Discard, env); err != nil {
		t.Fatal(err)
	}
	if report, ok, err := radiopresence.Read(dir, scope, time.Now()); !ok || err != nil || report.Playing {
		t.Fatalf("stopped report=%+v ok=%t err=%v", report, ok, err)
	}
}
