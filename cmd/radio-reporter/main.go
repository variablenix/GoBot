// radio-reporter publishes live station state without modifying ListenBrainz.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/variablenix/GoBot/internal/feishinradio"
	"github.com/variablenix/GoBot/internal/radiopresence"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "radio-reporter:", err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out, diagnostic io.Writer, getenv func(string) string) error {
	if len(args) == 0 {
		return errors.New("usage: radio-reporter feishin|receive [options]")
	}
	opts := flag.NewFlagSet(args[0], flag.ContinueOnError)
	opts.SetOutput(diagnostic)
	switch args[0] {
	case "receive":
		dir := opts.String("dir", radiopresence.DefaultDir, "private GoBot report directory")
		network := opts.String("network", "", "IRC network configured in GoBot")
		account := opts.String("account", "", "authenticated IRC account allowed to see this report")
		if err := parse(opts, args[1:]); err != nil {
			return err
		}
		scope, err := radiopresence.AccountScope(*network, *account)
		if err != nil {
			return err
		}
		scanner := bufio.NewScanner(in)
		scanner.Buffer(make([]byte, 1024), radiopresence.MaxReport+1)
		for scanner.Scan() {
			report, err := radiopresence.Decode(scanner.Bytes())
			if err != nil {
				return err
			}
			if err := radiopresence.Write(*dir, scope, report); err != nil {
				return err
			}
		}
		return scanner.Err()
	case "feishin":
		port := opts.Int("port", 4333, "Feishin Remote port on 127.0.0.1")
		once := opts.Bool("once", false, "write one local snapshot and exit")
		if err := parse(opts, args[1:]); err != nil {
			return err
		}
		user, password := getenv("FEISHIN_REMOTE_USERNAME"), getenv("FEISHIN_REMOTE_PASSWORD")
		if user == "" || password == "" {
			return errors.New("configure local Feishin Remote credentials via FEISHIN_REMOTE_USERNAME and FEISHIN_REMOTE_PASSWORD")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return reportFeishin(ctx, out, diagnostic, *once, func(ctx context.Context) (radiopresence.Report, error) {
			return feishinradio.Snapshot(ctx, *port, user, password)
		})
	default:
		return errors.New("usage: radio-reporter feishin|receive [options]")
	}
}

func parse(opts *flag.FlagSet, args []string) error {
	if err := opts.Parse(args); err != nil {
		return err
	}
	if opts.NArg() != 0 {
		return errors.New("unexpected positional radio-reporter argument")
	}
	return nil
}

func reportFeishin(ctx context.Context, out, diagnostic io.Writer, once bool, read func(context.Context) (radiopresence.Report, error)) error {
	const interval = 5 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	enc := json.NewEncoder(out)
	var unavailable bool
	for ctx.Err() == nil {
		report, err := read(ctx)
		if err == nil {
			if err := enc.Encode(report); err != nil {
				return err
			}
			unavailable = false
		} else if once {
			return err
		} else if !unavailable && ctx.Err() == nil {
			// Don't publish a guessed station or refresh stale state when
			// the connection fails. GoBot will expire the last snapshot.
			fmt.Fprintln(diagnostic, "Feishin snapshot unavailable; check local Remote settings. Retrying.")
			unavailable = true
		}
		if once {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return nil
}
