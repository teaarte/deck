//go:build darwin

package sandbox

import (
	"os"
	"syscall"
	"time"
)

// AptInstalls says the system installs programs with apt; a Mac does not.
func AptInstalls() bool { return false }

// DenyShutsNested says Codex's own sandbox keeps a read path inside a denied one closed; sandbox-exec does not.
func DenyShutsNested() bool { return false }

// OwnSandboxInBox says a program's own sandbox runs inside the box, as it does under sandbox-exec.
func OwnSandboxInBox() bool { return true }

// ReadAt is when a file was last read, as far as the system keeps it.
func ReadAt(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return time.Unix(st.Atimespec.Unix())
	}
	return time.Time{}
}
