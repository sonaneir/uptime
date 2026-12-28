package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/sonaneir/uptime/internal/auth"
	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/storage"
)

var errTokenUsage = errors.New("usage: uptime token create|revoke NAME")

// tokenCommand creates or revokes an API token. It works with the database directly,
// because the first token cannot be created over an API that needs a token.
func tokenCommand(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	if len(args) != 2 || args[1] == "" {
		return errTokenUsage
	}
	action, name := args[0], args[1]

	if err := storage.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}

	store, err := storage.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()

	switch action {
	case "create":
		token := auth.NewToken()
		if err := store.CreateToken(ctx, name, auth.HashToken(token)); err != nil {
			return err
		}

		_, err = fmt.Fprintf(out, "%s\nSave it now: it cannot be shown again.\n", token)
	case "revoke":
		if err := store.RevokeToken(ctx, name); err != nil {
			return err
		}

		_, err = fmt.Fprintf(out, "Token %q is revoked.\n", name)
	default:
		return errTokenUsage
	}

	return err
}
