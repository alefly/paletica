package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"paletica/internal/catalog"
	"paletica/internal/web"
)

var version = "development"

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("paletica stopped", "error", err)
		os.Exit(1)
	}
}
func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: paletica serve|validate|publish|version [flags]")
	}
	if args[0] == "version" {
		fmt.Println(version)
		return nil
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	switch args[0] {
	case "validate":
		source := flags.String("source", "resources", "Bundle directory with levels.json and images/")
		previous := flags.String("previous", "", "Optional previously published content directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected positional arguments")
		}
		snapshot, err := catalog.Load(*source)
		if err != nil {
			return err
		}
		if *previous != "" {
			old, err := catalog.LoadPublished(*previous)
			if err != nil {
				return err
			}
			if err := catalog.Compatible(old, snapshot); err != nil {
				return err
			}
		}
		fmt.Printf("OK: %d levels, %d images, release %s\n", len(snapshot.Levels), len(snapshot.Images), snapshot.Release)
		return nil
	case "publish":
		source := flags.String("source", "resources", "Candidate bundle directory")
		resources := flags.String("resources", env("PALETICA_RESOURCES", "data/content"), "Published content directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected positional arguments")
		}
		release, err := catalog.Publish(*source, *resources)
		if err != nil {
			return err
		}
		fmt.Println("Published", release)
		return nil
	case "serve":
		listen := flags.String("listen", env("PALETICA_LISTEN", "127.0.0.1:8092"), "HTTP listen address")
		resources := flags.String("resources", env("PALETICA_RESOURCES", "data/content"), "Published content directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected positional arguments")
		}
		store, err := catalog.NewStore(*resources)
		if err != nil {
			return fmt.Errorf("load published catalog (run publish first): %w", err)
		}
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		handler, err := web.New(store, logger, version)
		if err != nil {
			return err
		}
		server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
		listener, err := net.Listen("tcp", *listen)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		done := make(chan error, 1)
		go func() { done <- server.Serve(listener) }()
		logger.Info("paletica started", "listen", listener.Addr().String(), "resources", *resources, "version", version)
		select {
		case err := <-done:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdown); err != nil {
				server.Close()
				return err
			}
			return nil
		}
	default:
		return fmt.Errorf("unknown command %q: use serve, validate, publish or version", args[0])
	}
}
