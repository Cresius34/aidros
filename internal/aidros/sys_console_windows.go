//go:build windows

package aidros

import (
	"syscall"
	"unsafe"
)

func win(dll *syscall.LazyDLL, name string, a ...uintptr) (uintptr, bool) {
	p := dll.NewProc(name)
	if err := p.Find(); err != nil {
		return 0, false
	}
	r, _, _ := p.Call(a...)
	return r, true
}

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

func setupConsole() bool {
	var pids [8]uint32
	n, ok := win(kernel32, "GetConsoleProcessList",
		uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if ok && n == 1 {
		if hwnd, ok := win(kernel32, "GetConsoleWindow"); ok && hwnd != 0 {
			const swHide = 0
			win(u32s, "ShowWindow", hwnd, swHide)
		}
		win(kernel32, "FreeConsole")
		return false
	}

	configureConsole()
	return true
}

func configureConsole() {
	const (
		cpUTF8                          = 65001
		enableVirtualTerminalProcessing = 0x0004
		stdOutputHandle                 = ^uintptr(10)
	)
	win(kernel32, "SetConsoleOutputCP", uintptr(cpUTF8))
	win(kernel32, "SetConsoleCP", uintptr(cpUTF8))
	h, ok := win(kernel32, "GetStdHandle", stdOutputHandle)
	if !ok {
		return
	}
	var mode uint32
	if r, ok := win(kernel32, "GetConsoleMode", h, uintptr(unsafe.Pointer(&mode))); ok && r != 0 {
		win(kernel32, "SetConsoleMode", h, uintptr(mode|enableVirtualTerminalProcessing))
	}
}

func appWarning() string { return "" }
