package egress

import (
	"context"
	"net/netip"
)

// Lookup gives the addresses of a name as deck resolves it, the names a test stands in included.
func Lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	return resolve(ctx, host)
}
