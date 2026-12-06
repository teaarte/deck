package egress

import (
	"context"
	"net"
)

var _, _ = net.DefaultResolver.LookupNetIP(context.Background(), "ip", "x")
