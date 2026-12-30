package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/snskArora/koshpal/internal/config"
	"github.com/snskArora/koshpal/internal/directory"
	"github.com/snskArora/koshpal/internal/store"
)

func admin(args []string) error {
	if len(args) != 3 || args[0] != "relink-user" {
		usage()
		os.Exit(2)
	}
	name, sub := args[1], args[2]
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	if cfg.OIDC.Issuer == "" {
		return errors.New("relink-user needs the OIDC settings of the server")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	if cfg.LookupURL != "" {
		p, err := directory.New(cfg.LookupURL, cfg.LookupKey).BySub(ctx, sub)
		if err != nil {
			return fmt.Errorf("check the new identity: %w", err)
		}
		if p.Username != name || !p.Active {
			return fmt.Errorf("the new identity is %q (active: %v), not an active %q", p.Username, p.Active, name)
		}
	}
	u, err := st.RelinkUser(ctx, name, cfg.OIDC.Issuer, sub)
	if err != nil {
		return err
	}
	fmt.Printf("%s now belongs to %s. Their sessions are ended, and their SSH keys and access tokens removed.\n", u.Name, sub)
	return nil
}
