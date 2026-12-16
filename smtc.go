package main

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const RO_INIT_MULTITHREADED = 1

var (
	combase             = syscall.NewLazyDLL("combase.dll")
	procRoInitialize    = combase.NewProc("RoInitialize")
	procRoUninitialize  = combase.NewProc("RoUninitialize")
	procRoGetActFactory = combase.NewProc("RoGetActivationFactory")
	procWinCreateString = combase.NewProc("WindowsCreateString")
	procWinDeleteString = combase.NewProc("WindowsDeleteString")

	IID_IAsyncInfo                                             = GUID{0x00000036, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	IID_IGlobalSystemMediaTransportControlsSessionManagerStatics = GUID{0x2050C4EE, 0x11A0, 0x57DE, [8]byte{0xAE, 0xD7, 0xC9, 0x7C, 0x70, 0x33, 0x82, 0x45}}
)

func createHString(s string) uintptr {
	u16, _ := syscall.UTF16FromString(s)
	var hstr uintptr
	procWinCreateString.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&hstr)))
	return hstr
}

func queryInterface(obj uintptr, iid *GUID) uintptr {
	var out uintptr
	vtable := *(*[3]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj))))
	ret, _, _ := syscall.SyscallN(vtable[0], obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if ret != 0 {
		return 0
	}
	return out
}

func waitAsyncMTA(asyncOp uintptr) bool {
	asyncInfo := queryInterface(asyncOp, &IID_IAsyncInfo)
	if asyncInfo == 0 {
		return false
	}
	defer release(asyncInfo)

	vtableInfo := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(asyncInfo))))
	for i := 0; i < 200; i++ {
		var status int32
		ret, _, _ := syscall.SyscallN(vtableInfo[7], asyncInfo, uintptr(unsafe.Pointer(&status)))
		if ret != 0 {
			return false
		}
		if status == 1 {
			return true
		}
		if status > 1 {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
	return false
}

// smtcCommand (индексы vtable IGlobalSystemMediaTransportControlsSession):
// 10 = TryPlayAsync (строгий включатель)
// 11 = TryPauseAsync (строгий выключатель)
// 12 = TryStopAsync
// 16 = TrySkipNextAsync
// 17 = TrySkipPreviousAsync
func smtcCommand(methodIdx int) bool {
	done := make(chan bool, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procRoInitialize.Call(RO_INIT_MULTITHREADED)
		if hr == 0 || hr == 1 {
			defer procRoUninitialize.Call()
		}

		className := createHString("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager")
		if className == 0 {
			done <- false
			return
		}
		defer procWinDeleteString.Call(className)

		var factory uintptr
		ret, _, _ := procRoGetActFactory.Call(
			className,
			uintptr(unsafe.Pointer(&IID_IGlobalSystemMediaTransportControlsSessionManagerStatics)),
			uintptr(unsafe.Pointer(&factory)),
		)
		if ret != 0 || factory == 0 {
			done <- false
			return
		}
		defer release(factory)

		var asyncOpMgr uintptr
		vtableFactory := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(factory))))
		ret, _, _ = syscall.SyscallN(vtableFactory[6], factory, uintptr(unsafe.Pointer(&asyncOpMgr)))
		if ret != 0 || asyncOpMgr == 0 {
			done <- false
			return
		}
		defer release(asyncOpMgr)

		if !waitAsyncMTA(asyncOpMgr) {
			done <- false
			return
		}

		var sessionMgr uintptr
		vtableAsyncMgr := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(asyncOpMgr))))
		ret, _, _ = syscall.SyscallN(vtableAsyncMgr[8], asyncOpMgr, uintptr(unsafe.Pointer(&sessionMgr)))
		if ret != 0 || sessionMgr == 0 {
			done <- false
			return
		}
		defer release(sessionMgr)

		var session uintptr
		vtableMgr := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(sessionMgr))))
		ret, _, _ = syscall.SyscallN(vtableMgr[6], sessionMgr, uintptr(unsafe.Pointer(&session)))
		if ret != 0 || session == 0 {
			fmt.Println("[SMTC] Нет активной медиасессии.")
			done <- false
			return
		}
		defer release(session)

		var asyncOpAction uintptr
		vtableSess := *(*[26]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(session))))
		ret, _, _ = syscall.SyscallN(vtableSess[methodIdx], session, uintptr(unsafe.Pointer(&asyncOpAction)))
		if ret != 0 || asyncOpAction == 0 {
			done <- false
			return
		}
		defer release(asyncOpAction)

		if !waitAsyncMTA(asyncOpAction) {
			done <- false
			return
		}

		var ok byte
		vtableAsyncAct := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(asyncOpAction))))
		syscall.SyscallN(vtableAsyncAct[8], asyncOpAction, uintptr(unsafe.Pointer(&ok)))
		done <- (ok != 0)
	}()

	return <-done
}
