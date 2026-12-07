package desktop

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func hideProcessWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, HideWindow: true}
}
