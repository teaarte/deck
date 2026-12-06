package health

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"deck2/internal/health"
	"deck2/internal/script"
	"deck2/internal/store/db"
)

// Settle writes the rows deck says of its machine at the start: no https row until the owner comes by plain http, the
// programs scripts run on and the box of foreign programs.
func (s *Service) Settle(ctx context.Context) error {
	if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return health.Clear(ctx, q, health.Of{}, health.HTTPS) }); err != nil {
		return err
	}
	box, boxText := s.Box()
	status, text := script.Health()
	if box == health.Error {
		status, text = health.Error, fmt.Sprintf("%s No script runs while deck cannot build the box of foreign programs: see the row sandbox.", text)
	}
	if err := health.Write(ctx, s.St, health.Of{}, health.Scripts, status, text); err != nil {
		return err
	}
	return health.Write(ctx, s.St, health.Of{}, health.Sandbox, box, boxText)
}

// Plain records that the owner reached deck at an address it does not sign in at, such as plain http from another
// machine: a passkey needs https, so the health row says how to put https in front of deck.
func (s *Service) Plain(address string, port int) {
	text := fmt.Sprintf("deck is opened at %s, an address it does not sign the owner in at: a passkey needs https; on this machine run tailscale serve --bg %d and tailscale serve --bg --https=8443 %d, or put deck behind a domain with Caddy, then start deck with -public and that https address", address, port, port+1)
	if err := health.Write(context.Background(), s.St, health.Of{}, health.HTTPS, health.Warning, text); err != nil {
		slog.Error("write health", "err", err)
	}
}

// Proxied says in health whether -proxy names the gateway of deck's network, as the compose of before did: deck takes
// no X-Forwarded-For from it.
func (s *Service) Proxied(gateway bool) {
	err := s.St.Tx(context.Background(), func(ctx context.Context, q *db.Queries) error {
		if !gateway {
			return health.Clear(ctx, q, health.Of{}, health.Proxy)
		}
		_, err := health.Set(ctx, q, s.St.Now(), health.Of{}, health.Proxy, health.Warning, "DECK_PROXY names gateway, and deck takes X-Forwarded-For from it no more: any container of the host comes from it; drop gateway from DECK_PROXY in .env or take compose.yaml of this release, and the clients of the host's tailscale serve count as one address")
		return err
	})
	if err != nil {
		slog.Error("write health", "err", err)
	}
}

// Tailscale says in health that the built-in Tailscale is gone when deck is started with -tailscale; else its rows go.
func (s *Service) Tailscale(asked bool) {
	err := s.St.Tx(context.Background(), func(ctx context.Context, q *db.Queries) error {
		if err := health.Clear(ctx, q, health.Of{}, health.Tailscale); err != nil || !asked {
			return errors.Join(err, health.Clear(ctx, q, health.Of{}, health.BuiltinTailscale))
		}
		_, err := health.Set(ctx, q, s.St.Now(), health.Of{}, health.BuiltinTailscale, health.Warning,
			"the built-in Tailscale is gone and deck is not on the tailnet: put Tailscale on the host as docs/install.md says in \"Moving off the built-in Tailscale\", then remove -tailscale or DECK_TAILSCALE")
		return err
	})
	if err != nil {
		slog.Error("write health", "err", err)
	}
}
