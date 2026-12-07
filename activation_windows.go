package main

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

func activateRunningWindow() bool {
	window := w32.FindWindowW(nil, w32.MustStringToUTF16Ptr(appName))
	if window == 0 || !isEditorWindow(window) {
		return false
	}

	if w32.IsWindowMinimised(uintptr(window)) {
		w32.ShowWindowAsync(window, w32.SW_RESTORE)
	} else if !w32.IsWindowVisible(window) {
		w32.ShowWindowAsync(window, w32.SW_SHOW)
	}
	if w32.SetForegroundWindow(window) == 0 {
		w32.FlashWindow(window, true)
	}
	return true
}

func isEditorWindow(window w32.HWND) bool {
	executable, err := os.Executable()
	if err != nil {
		return false
	}
	_, pid := w32.GetWindowThreadProcessId(window)
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(process)

	// The UTF-8 path size also bounds the UTF-16 size of a matching name.
	path := make([]uint16, len(executable)+1)
	length := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &length); err != nil {
		return false
	}
	return strings.EqualFold(executable, windows.UTF16ToString(path[:length]))
}
