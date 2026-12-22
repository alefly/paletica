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
	"paletica/internal/stats"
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
		return fmt.Errorf("usage: paletica serve|validate|publish|version|migrate|stats-check [flags]")
	}
	if args[0] == "version" {
		fmt.Println(version)
		return nil
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	switch args[0] {
	case "migrate", "stats-check":
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected positional arguments")
		}
		url := os.Getenv("PALETICA_DATABASE_URL")
		if url == "" {
			return fmt.Errorf("PALETICA_DATABASE_URL is required")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		database, err := stats.Open(ctx, url)
		if err != nil {
			return err
		}
		defer database.Close()
		if args[0] == "migrate" {
			if err = database.Migrate(ctx); err != nil {
				return err
			}
		}
		if err = database.Check(ctx); err != nil {
			return err
		}
		fmt.Println("Statistics database is ready")
		return nil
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
		var options []web.Option
		statisticsMode := "mock"
		if url := os.Getenv("PALETICA_DATABASE_URL"); url != "" {
			database, err := stats.Open(context.Background(), url)
			if err != nil {
				return err
			}
			defer database.Close()
			options = append(options, web.WithStatistics(database))
			statisticsMode = "postgres"
		}
		handler, err := web.New(store, logger, version, options...)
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
		logger.Info("paletica started", "listen", listener.Addr().String(), "resources", *resources, "version", version, "statistics", statisticsMode)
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
		return fmt.Errorf("unknown command %q: use serve, validate, publish, version, migrate or stats-check", args[0])
	}
}
