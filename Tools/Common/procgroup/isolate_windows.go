//go:build windows

// Package procgroup keeps the interrupt key away from the helper processes
// the tool starts, so that only the tool decides what it means.
package procgroup

import (
	"os/exec"
	"syscall"
)

// Isolate makes c start in its own process group. It must be called before c
// is started.
func Isolate(c *exec.Cmd) {
	if c.SysProcAttr == nil {
		c.SysProcAttr = &syscall.SysProcAttr{}
	}
	c.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}
