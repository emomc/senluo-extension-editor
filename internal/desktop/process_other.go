//go:build !windows

package desktop

import "os/exec"

func hideProcessWindow(_ *exec.Cmd) {}
