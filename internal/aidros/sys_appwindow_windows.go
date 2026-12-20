//go:build windows

package aidros

import (
	"fmt"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	pEnumWindows         = u32s.NewProc("EnumWindows")
	pGetClassNameW       = u32s.NewProc("GetClassNameW")
	pGetWindowTextW      = u32s.NewProc("GetWindowTextW")
	pIsWindowVisible     = u32s.NewProc("IsWindowVisible")
	pIsIconic            = u32s.NewProc("IsIconic")
	pShowWindowAW        = u32s.NewProc("ShowWindow")
	pSetForegroundWindow = u32s.NewProc("SetForegroundWindow")
	pGetForegroundWindow = u32s.NewProc("GetForegroundWindow")
	pSwitchToThisWindow  = u32s.NewProc("SwitchToThisWindow")
	pKeybdEvent          = u32s.NewProc("keybd_event")
	pSendMessageTimeoutW = u32s.NewProc("SendMessageTimeoutW")
	pGetDpiForWindow     = u32s.NewProc("GetDpiForWindow")
	pCreateIconFromResEx = u32s.NewProc("CreateIconFromResourceEx")
)

const (
	appWindowClass = "Chrome_WidgetWin_1"
	appWindowTitle = "Aidros"

	wmGetIcon       = 0x007F
	wmSetIcon       = 0x0080
	iconSmall       = 0
	iconBig         = 1
	swRestore       = 9
	smtoAbortIfHung = 0x0002
)

var (
	enumMu    sync.Mutex
	enumFound []uintptr
	enumCB    uintptr
	enumOnce  sync.Once
)

func windowString(proc *syscall.LazyProc, hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := proc.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func appWindows() []uintptr {
	enumOnce.Do(func() {
		enumCB = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
			if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
				return 1
			}
			if windowString(pGetClassNameW, hwnd) == appWindowClass && windowString(pGetWindowTextW, hwnd) == appWindowTitle {
				enumFound = append(enumFound, hwnd)
			}
			return 1
		})
	})
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFound = nil
	pEnumWindows.Call(enumCB, 0)
	return append([]uintptr(nil), enumFound...)
}

func focusAppWindow() bool {
	wins := appWindows()
	if len(wins) == 0 {
		return false
	}
	hwnd := wins[0]
	if min, _, _ := pIsIconic.Call(hwnd); min != 0 {
		pShowWindowAW.Call(hwnd, swRestore)
	}
	pSetForegroundWindow.Call(hwnd)
	if fg, _, _ := pGetForegroundWindow.Call(); fg != hwnd {
		const vkMenu, keyUp = 0x12, 0x0002
		pKeybdEvent.Call(vkMenu, 0, 0, 0)
		pKeybdEvent.Call(vkMenu, 0, keyUp, 0)
		pSetForegroundWindow.Call(hwnd)
		if fg, _, _ := pGetForegroundWindow.Call(); fg != hwnd {
			pSwitchToThisWindow.Call(hwnd, 1)
		}
	}
	return true
}

func sendMessage(hwnd, msg, wparam, lparam uintptr) uintptr {
	var res uintptr
	pSendMessageTimeoutW.Call(hwnd, msg, wparam, lparam, smtoAbortIfHung, 500, uintptr(unsafe.Pointer(&res)))
	return res
}

var (
	appIconMu sync.Mutex
	winIcons  = map[int]uintptr{}
)

func windowIconHandle(px int) uintptr {
	appIconMu.Lock()
	defer appIconMu.Unlock()
	if h, ok := winIcons[px]; ok {
		return h
	}
	png := BrandIconPNG(px)
	h, _, _ := pCreateIconFromResEx.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)), 1, 0x00030000, uintptr(px), uintptr(px), 0)
	winIcons[px] = h
	return h
}

func windowDPI(hwnd uintptr) int {
	if pGetDpiForWindow.Find() != nil {
		return 96
	}
	if d, _, _ := pGetDpiForWindow.Call(hwnd); d >= 96 {
		return int(d)
	}
	return 96
}

func appWindowIconSizes(dpi int) (big, small int) {
	return (24*dpi + 48) / 96, (16*dpi + 48) / 96
}

func applyAppWindowIcon(hwnd uintptr) (prevBig, prevSmall uintptr) {
	big, small := appWindowIconSizes(windowDPI(hwnd))
	hb, hs := windowIconHandle(big), windowIconHandle(small)
	if hb == 0 || hs == 0 {
		return 0, 0
	}
	prevBig, prevSmall = sendMessage(hwnd, wmGetIcon, iconBig, 0), sendMessage(hwnd, wmGetIcon, iconSmall, 0)
	if prevBig != hb {
		sendMessage(hwnd, wmSetIcon, iconBig, hb)
	}
	if prevSmall != hs {
		sendMessage(hwnd, wmSetIcon, iconSmall, hs)
	}
	return prevBig, prevSmall
}

func keepAppWindowIcon() {
	for {
		for _, hwnd := range appWindows() {
			applyAppWindowIcon(hwnd)
		}
		time.Sleep(2 * time.Second)
	}
}

func cmdWindowIcon(args []string) error {
	wait := 8
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			wait = n
		}
	}
	wins := appWindows()
	if len(wins) == 0 {
		return fmt.Errorf("aucune fenêtre Aidros ouverte")
	}
	type prev struct{ hwnd, big, small uintptr }
	var saved []prev
	for _, hwnd := range wins {
		dpi := windowDPI(hwnd)
		big, small := appWindowIconSizes(dpi)
		pb, ps := applyAppWindowIcon(hwnd)
		saved = append(saved, prev{hwnd, pb, ps})
		fmt.Printf("fenêtre %#x : %d ppp, icônes %d px et %d px posées\n", hwnd, dpi, big, small)
	}
	time.Sleep(time.Duration(wait) * time.Second)
	for _, p := range saved {
		sendMessage(p.hwnd, wmSetIcon, iconBig, p.big)
		sendMessage(p.hwnd, wmSetIcon, iconSmall, p.small)
	}
	fmt.Println("icônes d'origine remises")
	return nil
}
