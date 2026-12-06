package main

import (
	"context"
	"net"
)

var _, _ = net.DefaultResolver.LookupHost(context.Background(), "x")
var _, _ = net.LookupIP("x")
var _ = &net.Resolver{}
