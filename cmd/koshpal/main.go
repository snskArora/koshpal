package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/snskArora/koshpal/internal/auth"
	"github.com/snskArora/koshpal/internal/config"
	"github.com/snskArora/koshpal/internal/directory"
	"github.com/snskArora/koshpal/internal/git"
	"github.com/snskArora/koshpal/internal/secretbox"
	"github.com/snskArora/koshpal/internal/store"
	"github.com/snskArora/koshpal/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "admin":
		err = admin(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		slog.Error("exit", "err", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage:\n  koshpal serve\n  koshpal admin relink-user <username> <new sub>")
}

func serve() error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	repos, err := git.Open(cfg.DataDir)
	if err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	deps := web.Deps{DB: st, Issuer: cfg.OIDC.Issuer, Store: st, Repos: repos}
	if cfg.DevUser != "" {
		dev, err := st.EnsureUser(ctx, cfg.DevUser, true)
		if err != nil {
			return fmt.Errorf("dev user: %w", err)
		}
		slog.Warn("dev mode: every request acts as one user, do not expose this server", "user", dev.Name)
		deps.Auth = auth.Fixed(auth.User{ID: dev.ID, Name: dev.Name, SiteAdmin: dev.SiteAdmin})
	} else {
		box, err := secretbox.New(cfg.SecretKey)
		if err != nil {
			return fmt.Errorf("KOSHPAL_SECRET_KEY: %w", err)
		}
		login := auth.NewOIDC(cfg, st, box, web.Message)
		deps.Auth, deps.Login = login.Middleware, login
		if cfg.LookupURL != "" {
			deps.People = directory.New(cfg.LookupURL, cfg.LookupKey)
		}
	}
	go st.CleanupDaily(ctx)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           web.Router(deps),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.Listen)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
