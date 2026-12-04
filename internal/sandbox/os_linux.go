//go:build linux

package sandbox

import (
	"os"
	"syscall"
	"time"
)

// AptInstalls says the system installs programs with apt: deck's image, WSL and the Linux it runs on.
func AptInstalls() bool { return true }

// DenyShutsNested says Codex's own sandbox (bubblewrap) keeps a read path inside a denied one closed.
func DenyShutsNested() bool { return true }

// OwnSandboxInBox says a program's own sandbox runs inside the box; bubblewrap gives it no user namespace.
func OwnSandboxInBox() bool { return false }

// ReadAt is when a file was last read, as far as the system keeps it.
func ReadAt(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return time.Unix(st.Atim.Unix())
	}
	return time.Time{}
}
