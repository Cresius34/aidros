//go:build windows

package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	k32td              = syscall.NewLazyDLL("kernel32.dll")
	pCreateActCtxW     = k32td.NewProc("CreateActCtxW")
	pActivateActCtx    = k32td.NewProc("ActivateActCtx")
	pDeactivateActCtx  = k32td.NewProc("DeactivateActCtx")
	pReleaseActCtx     = k32td.NewProc("ReleaseActCtx")
	pSetThreadDpiAwCtx = u32s.NewProc("SetThreadDpiAwarenessContext")
	invalidHandleValue = ^uintptr(0)
	dpiPerMonitorV2    = ^uintptr(3)
	tdIconInformation  = uintptr(0xFFFD)
	appIconResource    = uintptr(1)
)

const (
	actCtxResourceNameValid = 0x008
	actCtxAssemblyDirValid  = 0x004
	tdcbfOK                 = 0x1
	tdcbfYes                = 0x2
	tdcbfNo                 = 0x4
)

type actCtxW struct {
	cbSize              uint32
	dwFlags             uint32
	lpSource            *uint16
	wProcessorArch      uint16
	wLangID             uint16
	lpAssemblyDirectory *uint16
	lpResourceName      uintptr
	lpApplicationName   *uint16
	hModule             uintptr
}

func taskDialog(text, title string, flags uintptr) (int, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	sysDir := filepath.Join(os.Getenv("SystemRoot"), "System32")
	src, err1 := syscall.UTF16PtrFromString(filepath.Join(sysDir, "shell32.dll"))
	dir, err2 := syscall.UTF16PtrFromString(sysDir)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	ctx := actCtxW{dwFlags: actCtxResourceNameValid | actCtxAssemblyDirValid, lpSource: src, lpAssemblyDirectory: dir, lpResourceName: 124}
	ctx.cbSize = uint32(unsafe.Sizeof(ctx))
	h, _, _ := pCreateActCtxW.Call(uintptr(unsafe.Pointer(&ctx)))
	if h == 0 || h == invalidHandleValue {
		return 0, false
	}
	defer pReleaseActCtx.Call(h)
	var cookie uintptr
	if ok, _, _ := pActivateActCtx.Call(h, uintptr(unsafe.Pointer(&cookie))); ok == 0 {
		return 0, false
	}
	defer pDeactivateActCtx.Call(0, cookie)

	comctl, err := syscall.LoadLibrary("comctl32.dll")
	if err != nil {
		return 0, false
	}
	proc, err := syscall.GetProcAddress(comctl, "TaskDialog")
	if err != nil {
		return 0, false
	}

	if pSetThreadDpiAwCtx.Find() == nil {
		if old, _, _ := pSetThreadDpiAwCtx.Call(dpiPerMonitorV2); old != 0 {
			defer pSetThreadDpiAwCtx.Call(old)
		}
	}

	main, content, _ := strings.Cut(strings.TrimSpace(text), "\n\n")
	pTitle, _ := syscall.UTF16PtrFromString(title)
	pMain, _ := syscall.UTF16PtrFromString(strings.TrimSpace(main))
	pContent, _ := syscall.UTF16PtrFromString(strings.TrimSpace(content))
	buttons := uintptr(tdcbfOK)
	if flags&mbYesNo != 0 {
		buttons = tdcbfYes | tdcbfNo
	}
	hInst, _, _ := pGetModuleHandleW.Call(0)
	icon := appIconResource
	if hInst == 0 {
		icon = tdIconInformation
	}
	var pressed int32
	hr, _, _ := syscall.SyscallN(proc, 0, hInst, uintptr(unsafe.Pointer(pTitle)), uintptr(unsafe.Pointer(pMain)),
		uintptr(unsafe.Pointer(pContent)), buttons, icon, uintptr(unsafe.Pointer(&pressed)))
	if int32(hr) < 0 || pressed == 0 {
		return 0, false
	}
	return int(pressed), true
}

func cmdDialogTest(args []string) error {
	r := messageBox("Mettre à jour Aidros en version "+Version+" ?\n\n"+
		"Aidros est en cours d'exécution (version "+Version+"). Il sera fermé, mis à jour, puis relancé.\n\n"+
		"Non garde la version actuelle.", "Mise à jour d'Aidros", mbYesNo|mbIconQuestion)
	fmt.Println("bouton :", r)
	return nil
}
