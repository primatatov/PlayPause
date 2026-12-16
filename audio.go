package main

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procKeybdEvent       = user32.NewProc("keybd_event")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procFreeConsole      = syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole")

	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
)

const (
	VK_MEDIA_NEXT_TRACK = 0xB0
	VK_MEDIA_PREV_TRACK = 0xB1
	VK_MEDIA_STOP       = 0xB2
	VK_MEDIA_PLAY_PAUSE = 0xB3
	KEYEVENTF_KEYUP     = 0x0002

	CLSCTX_ALL  = 23
	eRender     = 0
	eMultimedia = 1
)

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	CLSID_MMDeviceEnumerator   = GUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	IID_IMMDeviceEnumerator    = GUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	IID_IAudioEndpointVolume   = GUID{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
	IID_IAudioMeterInformation = GUID{0xC02216F6, 0x8C67, 0x4B5B, [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}

	IID_IUnknown              = GUID{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	IID_IMMNotificationClient = GUID{0x7991EEC9, 0x7E89, 0x4D85, [8]byte{0x83, 0x90, 0x6C, 0x70, 0x3C, 0xEC, 0x60, 0xC0}}
)

func utf16PtrToString(p uintptr) string {
	if p == 0 {
		return ""
	}
	var chars []uint16
	for i := uintptr(0); i < 512; i++ {
		ch := *(*uint16)(unsafe.Pointer(p + i*2))
		if ch == 0 {
			break
		}
		chars = append(chars, ch)
	}
	return syscall.UTF16ToString(chars)
}

func getDefaultDevice() (enumerator uintptr, device uintptr) {
	ret, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&CLSID_MMDeviceEnumerator)),
		0,
		CLSCTX_ALL,
		uintptr(unsafe.Pointer(&IID_IMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if ret != 0 || enumerator == 0 {
		return 0, 0
	}

	vtableEnum := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(enumerator))))
	ret, _, _ = syscall.SyscallN(vtableEnum[4], enumerator, eRender, eMultimedia, uintptr(unsafe.Pointer(&device)))
	if ret != 0 || device == 0 {
		release(enumerator)
		return 0, 0
	}
	return enumerator, device
}

func getCurrentDefaultDeviceID() string {
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()

	enumerator, device := getDefaultDevice()
	if device == 0 {
		return ""
	}
	defer release(device)
	defer release(enumerator)

	var idPtr uintptr
	vtableDev := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(device))))
	ret, _, _ := syscall.SyscallN(vtableDev[5], device, uintptr(unsafe.Pointer(&idPtr)))
	if ret != 0 || idPtr == 0 {
		return ""
	}
	return utf16PtrToString(idPtr)
}

func isAudioPlaying() bool {
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()

	enumerator, device := getDefaultDevice()
	if device == 0 {
		return false
	}
	defer release(device)
	defer release(enumerator)

	var meter uintptr
	vtableDev := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(device))))
	ret, _, _ := syscall.SyscallN(vtableDev[3], device, uintptr(unsafe.Pointer(&IID_IAudioMeterInformation)), CLSCTX_ALL, 0, uintptr(unsafe.Pointer(&meter)))
	if ret != 0 || meter == 0 {
		return false
	}
	defer release(meter)

	var peakBits uint32
	vtableMeter := *(*[5]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(meter))))
	ret, _, _ = syscall.SyscallN(vtableMeter[3], meter, uintptr(unsafe.Pointer(&peakBits)))
	if ret != 0 {
		return false
	}

	return math.Float32frombits(peakBits) > 0.0001
}

func getMute() bool {
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()

	enumerator, device := getDefaultDevice()
	if device == 0 {
		return false
	}
	defer release(device)
	defer release(enumerator)

	var endpointVol uintptr
	vtableDev := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(device))))
	ret, _, _ := syscall.SyscallN(vtableDev[3], device, uintptr(unsafe.Pointer(&IID_IAudioEndpointVolume)), CLSCTX_ALL, 0, uintptr(unsafe.Pointer(&endpointVol)))
	if ret != 0 || endpointVol == 0 {
		return false
	}
	defer release(endpointVol)

	var muted int32
	vtableVol := *(*[20]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(endpointVol))))
	syscall.SyscallN(vtableVol[15], endpointVol, uintptr(unsafe.Pointer(&muted)))
	return muted != 0
}

func setMute(mute bool) {
	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()

	enumerator, device := getDefaultDevice()
	if device == 0 {
		return
	}
	defer release(device)
	defer release(enumerator)

	var endpointVol uintptr
	vtableDev := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(device))))
	ret, _, _ := syscall.SyscallN(vtableDev[3], device, uintptr(unsafe.Pointer(&IID_IAudioEndpointVolume)), CLSCTX_ALL, 0, uintptr(unsafe.Pointer(&endpointVol)))
	if ret != 0 || endpointVol == 0 {
		return
	}
	defer release(endpointVol)

	var muteVal uintptr
	if mute {
		muteVal = 1
	}
	vtableVol := *(*[20]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(endpointVol))))
	syscall.SyscallN(vtableVol[14], endpointVol, muteVal, 0)
}

func release(obj uintptr) {
	if obj == 0 {
		return
	}
	vtable := *(*[3]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(obj))))
	syscall.SyscallN(vtable[2], obj)
}

func sendKey(vk uintptr) {
	procKeybdEvent.Call(vk, 0, 0, 0)
	procKeybdEvent.Call(vk, 0, KEYEVENTF_KEYUP, 0)
}
