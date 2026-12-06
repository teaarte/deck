//go:build darwin

package sandbox

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"deck2/internal/home"
)

type seatbelt struct{}

func platform() *seatbelt { return &seatbelt{} }

func (*seatbelt) Name() string { return "sandbox-exec" }

func (*seatbelt) Check() error {
	_, err := exec.LookPath("/usr/bin/sandbox-exec")
	return err
}

func (*seatbelt) Listen(string) (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }

func (*seatbelt) Addr(ln net.Listener) string { return ln.Addr().String() }

func (*seatbelt) Command(ctx context.Context, p Policy) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", append([]string{"-p", profile(p), "--"}, p.Argv...)...)
	cmd.Dir, cmd.Env = p.Dir, p.Env
	return group(cmd), nil
}

// services are the system services a confined program may look up: user and group names, logging, TLS trust.
var services = []string{"com.apple.system.opendirectoryd.libinfo", "com.apple.system.notification_center",
	"com.apple.system.logger", "com.apple.logd", "com.apple.diagnosticd", "com.apple.trustd", "com.apple.trustd.agent",
	"com.apple.SecurityServer", "com.apple.system.DirectoryService.libinfo_v1", "com.apple.bsd.dirhelper",
	"com.apple.coreservices.launchservicesd", "com.apple.lsd.mapdb", "com.apple.cfprefsd.daemon", "com.apple.cfprefsd.agent"}

// sysctls are what the machine and its system are; the processes on it are not.
const sysctls = `(allow sysctl-read (sysctl-name-prefix "hw.") (sysctl-name-prefix "machdep.") (sysctl-name-prefix "kern.")
  (sysctl-name-prefix "vm.") (sysctl-name-prefix "sysctl.") (sysctl-name-prefix "user.") (sysctl-name-prefix "net.routetable")
  (sysctl-name "security.mac.lockdown_mode_state"))
(deny sysctl-read (sysctl-name-prefix "kern.proc"))
`

func profile(p Policy) string {
	var b strings.Builder
	b.WriteString("(version 1)\n(deny default)\n")
	b.WriteString("(allow process-exec process-fork file-read-metadata ipc-posix-shm iokit-open pseudo-tty)\n")
	b.WriteString(sysctls)
	b.WriteString("(allow signal (target same-sandbox))\n(allow file-read*)\n")
	for _, h := range p.Hide {
		fmt.Fprintf(&b, "(deny file-read* (subpath %s))\n", quote(real(h)))
	}
	for _, r := range p.Read {
		fmt.Fprintf(&b, "(allow file-read* (subpath %s))\n", quote(r))
	}
	for _, h := range p.Private {
		fmt.Fprintf(&b, "(deny file-read* (subpath %s))\n", quote(real(h)))
	}
	for _, w := range p.Write {
		fmt.Fprintf(&b, "(allow file-read* file-write* (subpath %s))\n", quote(w))
	}
	// A later rule wins: a store inside a folder the box writes stays closed after the allows of Write.
	for _, h := range p.Private {
		if slices.ContainsFunc(p.Write, func(w string) bool { return home.Inside(w, real(h)) }) {
			fmt.Fprintf(&b, "(deny file-read* file-write* (subpath %s))\n", quote(real(h)))
		}
	}
	for _, w := range p.Write {
		if fi, err := os.Lstat(w); err == nil && fi.IsDir() {
			// The folder itself stays the one deck made: never removed, renamed or put back as a link.
			fmt.Fprintf(&b, "(deny file-write-unlink file-write-create (literal %s))\n", quote(w))
		}
	}
	open := append(slices.Clone(p.Read), p.Write...)
	for _, d := range ancestors(open) {
		fmt.Fprintf(&b, "(allow file-read-metadata (literal %s))\n", quote(d))
		hidden := slices.ContainsFunc(p.Hide, func(h string) bool { return home.Within(real(h), d) })
		if hidden && !slices.ContainsFunc(open, func(o string) bool { return home.Within(o, d) }) {
			fmt.Fprintf(&b, "(deny file-read-data (literal %s) (with no-report))\n", quote(d))
		}
	}
	for _, h := range p.Secret {
		fmt.Fprintf(&b, "(deny file-read* file-write* (literal %s))\n", quote(real(h)))
	}
	b.WriteString(`(allow file-write* file-ioctl (literal "/dev/null") (literal "/dev/zero") (literal "/dev/tty") (literal "/dev/dtracehelper"))` + "\n")
	b.WriteString("(allow mach-lookup")
	for _, s := range services {
		fmt.Fprintf(&b, " (global-name %s)", quote(s))
	}
	b.WriteString(")\n")
	if p.Door != nil {
		_, port, _ := net.SplitHostPort(p.Door.ln.Addr().String())
		fmt.Fprintf(&b, "(allow system-socket)\n(allow network-outbound (remote ip \"localhost:%s\"))\n", port)
	}
	return b.String()
}

// ancestors are the folders above paths: a program resolves the path of a folder it may read, and a look into a
// hidden one, as a bundler that walks up for its packages does, stays closed without a report.
func ancestors(paths []string) []string {
	var out []string
	for _, p := range paths {
		for d := filepath.Dir(p); d != "/" && !slices.Contains(out, d); d = filepath.Dir(d) {
			out = append(out, d)
		}
	}
	return out
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
