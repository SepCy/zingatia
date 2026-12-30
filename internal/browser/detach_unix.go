//go:build unix

package browser

import (
	"os/exec"
	"syscall"
)

// A new session keeps the browser alive when the terminal of zing closes.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
