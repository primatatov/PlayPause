package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	DEVICE_STATE_ACTIVE     = 0x00000001
	DEVICE_STATE_DISABLED   = 0x00000002
	DEVICE_STATE_NOTPRESENT = 0x00000004
	DEVICE_STATE_UNPLUGGED  = 0x00000008

	DETACHED_PROCESS = 0x00000008
	CREATE_NO_WINDOW = 0x08000000

	TH32CS_SNAPPROCESS = 0x00000002
	PROCESS_TERMINATE  = 0x0001

	HKEY_CURRENT_USER = 0x80000001
	KEY_SET_VALUE     = 0x0002
	REG_SZ            = 1
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snap = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW      = kernel32.NewProc("Process32FirstW")
	procProcess32NextW       = kernel32.NewProc("Process32NextW")
	procOpenProcess          = kernel32.NewProc("OpenProcess")
	procTerminateProcess     = kernel32.NewProc("TerminateProcess")
	procCloseHandle          = kernel32.NewProc("CloseHandle")

	advapi32           = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW  = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValW  = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey    = advapi32.NewProc("RegCloseKey")

	// Глобальные ссылки, чтобы сборщик мусора Go не переместил и не удалил COM-объект
	globalClient *notificationClient
	globalVtbl   *notificationClientVtbl
)

type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

type notificationClientVtbl struct {
	QueryInterface         uintptr
	AddRef                 uintptr
	Release                uintptr
	OnDeviceStateChanged   uintptr
	OnDeviceAdded          uintptr
	OnDeviceRemoved        uintptr
	OnDefaultDeviceChanged uintptr
	OnPropertyValueChanged uintptr
}

type notificationClient struct {
	vtbl             *notificationClientVtbl
	mu               sync.Mutex
	currentDefaultID string
	lastTriggerTime  time.Time
}

func (c *notificationClient) onDefaultDeviceChanged(flow int32, role int32, pwstrDeviceId uintptr) {
	if flow != eRender || role != eMultimedia {
		return
	}
	newID := utf16PtrToString(pwstrDeviceId)
	if newID != "" {
		c.mu.Lock()
		c.currentDefaultID = newID
		c.mu.Unlock()
		fmt.Printf("[%s] Активный выход теперь: %s\n", time.Now().Format("15:04:05"), newID)
	}
}

func (c *notificationClient) onDeviceStateChanged(pwstrDeviceId uintptr, dwNewState uint32) {
	if dwNewState != DEVICE_STATE_UNPLUGGED && dwNewState != DEVICE_STATE_NOTPRESENT {
		return
	}

	devID := utf16PtrToString(pwstrDeviceId)
	if devID == "" {
		return
	}

	c.mu.Lock()
	if devID != c.currentDefaultID || time.Since(c.lastTriggerTime) < 1000*time.Millisecond {
		c.mu.Unlock()
		return
	}
	c.lastTriggerTime = time.Now()
	c.currentDefaultID = ""
	c.mu.Unlock()

	go func(disconnectedID string) {
		fmt.Printf("[%s] Активные наушники отключены (%s) -> строгая пауза...\n", time.Now().Format("15:04:05"), disconnectedID)
		time.Sleep(40 * time.Millisecond)

		wasMuted := getMute()
		if !wasMuted {
			setMute(true)
		}

		smtcCommand(11) // TryPauseAsync

		if !wasMuted {
			time.Sleep(150 * time.Millisecond)
			setMute(false)
		}
		fmt.Printf("[%s] Готово.\n", time.Now().Format("15:04:05"))
	}(devID)
}

func startBackgroundWatcher() {
	stopBackgroundWatcher(true)

	exePath, err := os.Executable()
	if err != nil {
		exePath = os.Args[0]
	}

	cmd := exec.Command(exePath, "--daemon")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: DETACHED_PROCESS | CREATE_NO_WINDOW,
		HideWindow:    true,
	}

	if err := cmd.Start(); err != nil {
		fmt.Printf("Ошибка запуска фонового процесса: %v\n", err)
		return
	}

	fmt.Printf("Фоновое наблюдение запущено (PID: %d).\n", cmd.Process.Pid)
}

func stopBackgroundWatcher(silent bool) {
	exePath, err := os.Executable()
	if err != nil {
		exePath = os.Args[0]
	}
	exeName := strings.ToLower(filepath.Base(exePath))
	currentPID := uint32(os.Getpid())

	snap, _, _ := procCreateToolhelp32Snap.Call(TH32CS_SNAPPROCESS, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return
	}
	defer procCloseHandle.Call(snap)

	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))

	ret, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	killed := 0
	for ret != 0 {
		name := strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:]))
		if name == exeName && pe.ProcessID != currentPID {
			hProc, _, _ := procOpenProcess.Call(PROCESS_TERMINATE, 0, uintptr(pe.ProcessID))
			if hProc != 0 {
				procTerminateProcess.Call(hProc, 0)
				procCloseHandle.Call(hProc)
				killed++
			}
		}
		ret, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	}

	if !silent {
		if killed > 0 {
			fmt.Printf("Фоновое наблюдение остановлено (завершено процессов: %d).\n", killed)
		} else {
			fmt.Println("Фоновый процесс не запущен.")
		}
	}
}

func setAutostart(enable bool) {
	subKey, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Run`)
	valName, _ := syscall.UTF16PtrFromString("PlayPause")

	var hKey uintptr
	ret, _, _ := procRegOpenKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(subKey)), 0, KEY_SET_VALUE, uintptr(unsafe.Pointer(&hKey)))
	if ret != 0 {
		fmt.Printf("Ошибка доступа к реестру (код %d).\n", ret)
		return
	}
	defer procRegCloseKey.Call(hKey)

	if enable {
		exePath, err := os.Executable()
		if err != nil {
			exePath = os.Args[0]
		}
		absPath, err := filepath.Abs(exePath)
		if err == nil {
			exePath = absPath
		}

		cmdLine := fmt.Sprintf(`"%s" --daemon`, exePath)
		cmdUTF16, _ := syscall.UTF16FromString(cmdLine)
		byteLen := uint32(len(cmdUTF16) * 2)

		ret, _, _ = procRegSetValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, REG_SZ, uintptr(unsafe.Pointer(&cmdUTF16[0])), uintptr(byteLen))
		if ret == 0 {
			fmt.Printf("Добавлено в автозагрузку Windows: %s\n", cmdLine)
		} else {
			fmt.Printf("Ошибка записи в автозагрузку (код %d).\n", ret)
		}
	} else {
		ret, _, _ = procRegDeleteValW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		if ret == 0 {
			fmt.Println("Удалено из автозагрузки Windows.")
		} else if ret == 2 {
			fmt.Println("Запись в автозагрузке не найдена.")
		} else {
			fmt.Printf("Ошибка удаления из автозагрузки (код %d).\n", ret)
		}
	}
}

func startWatcher(hideConsole bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if hideConsole {
		procFreeConsole.Call()
	}

	procCoInitializeEx.Call(0, 0)
	defer procCoUninitialize.Call()

	var enumerator uintptr
	ret, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&CLSID_MMDeviceEnumerator)),
		0,
		CLSCTX_ALL,
		uintptr(unsafe.Pointer(&IID_IMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if ret != 0 || enumerator == 0 {
		fmt.Println("Ошибка инициализации MMDeviceEnumerator")
		return
	}
	defer release(enumerator)

	globalVtbl = &notificationClientVtbl{
		QueryInterface: syscall.NewCallback(func(this uintptr, riid *GUID, ppv *uintptr) uintptr {
			if *riid == IID_IUnknown || *riid == IID_IMMNotificationClient {
				*ppv = this
				return 0
			}
			*ppv = 0
			return 0x80004002
		}),
		AddRef:  syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		Release: syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
		OnDeviceStateChanged: syscall.NewCallback(func(this uintptr, pwstrDeviceId uintptr, dwNewState uint32) uintptr {
			if globalClient != nil {
				globalClient.onDeviceStateChanged(pwstrDeviceId, dwNewState)
			}
			return 0
		}),
		OnDeviceAdded:   syscall.NewCallback(func(this uintptr, pwstrDeviceId uintptr) uintptr { return 0 }),
		OnDeviceRemoved: syscall.NewCallback(func(this uintptr, pwstrDeviceId uintptr) uintptr { return 0 }),
		OnDefaultDeviceChanged: syscall.NewCallback(func(this uintptr, flow int32, role int32, pwstrDeviceId uintptr) uintptr {
			if globalClient != nil {
				globalClient.onDefaultDeviceChanged(flow, role, pwstrDeviceId)
			}
			return 0
		}),
		OnPropertyValueChanged: syscall.NewCallback(func(this uintptr, pwstrDeviceId uintptr, key uintptr) uintptr { return 0 }),
	}

	globalClient = &notificationClient{
		vtbl:             globalVtbl,
		currentDefaultID: getCurrentDefaultDeviceID(),
	}

	vtableEnum := *(*[10]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(enumerator))))
	ret, _, _ = syscall.SyscallN(vtableEnum[6], enumerator, uintptr(unsafe.Pointer(globalClient)))
	if ret != 0 {
		fmt.Println("Ошибка регистрации IMMNotificationClient")
		return
	}

	if !hideConsole {
		fmt.Printf("[%s] Наблюдение запущено. Текущий выход: %s\n", time.Now().Format("15:04:05"), globalClient.currentDefaultID)
	}

	var msg [7]uintptr
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
	}

	runtime.KeepAlive(globalClient)
	runtime.KeepAlive(globalVtbl)
}
