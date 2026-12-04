//go:build linux

package sandbox

import "runtime"

func f() string { return runtime.GOOS }
