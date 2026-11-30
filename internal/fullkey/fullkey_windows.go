//go:build windows

package fullkey

import (
	"log/slog"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"osat/internal/winutil"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHook   = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procSetWinEventHook     = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent      = user32.NewProc("UnhookWinEvent")
	procGetMessage          = user32.NewProc("GetMessageW")
	procPostThreadMessage   = user32.NewProc("PostThreadMessageW")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
)

const (
	whKeyboardLL     = 13
	wmKeyUp          = 0x0101
	wmSysKeyUp       = 0x0105
	wmQuit           = 0x0012
	eventObjectFocus = 0x8005
	llkhfAltDown     = 0x20
)

type kbdllhookstruct struct {
	VkCode, ScanCode, Flags, Time uint32
	ExtraInfo                     uintptr
}

// Estado del gancho: hay uno solo por proceso y el gancho corre en el hilo que arma Start.
var (
	mu       sync.Mutex
	hook     uintptr
	dec      decider
	toggleFn func()
	kbCB     = windows.NewCallback(keyboardProc)
	focusCB  = windows.NewCallback(focusProc)
)

// Start instala el gancho en un hilo propio (los ganchos de bajo nivel necesitan un bucle de mensajes)
// y devuelve con qué sacarlo. toggle se llama en otra goroutine: el gancho tiene que volver enseguida.
func Start(toggle func()) (stop func()) {
	mu.Lock()
	toggleFn = toggle
	mu.Unlock()
	tid := make(chan uint32)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		install()
		if hook == 0 {
			slog.Warn("pantalla completa: no se pudo instalar el gancho de teclado; F11 no anda con el foco en ventanas nativas")
		}
		// El control de mstsc (KeyboardHookMode=1) pone su propio gancho cuando toma el foco, y Windows llama
		// primero al más nuevo, que se traga las teclas. Reinstalar el nuestro en cada cambio de foco dentro
		// de osat lo vuelve a dejar adelante.
		ev, _, _ := procSetWinEventHook.Call(eventObjectFocus, eventObjectFocus, 0, focusCB, uintptr(windows.GetCurrentProcessId()), 0, 0)
		tid <- windows.GetCurrentThreadId()
		var msg [48]byte // MSG
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
		}
		if ev != 0 {
			procUnhookWinEvent.Call(ev)
		}
		uninstall()
	}()
	t := <-tid
	return func() { procPostThreadMessage.Call(uintptr(t), wmQuit, 0, 0) }
}

func install() {
	h, _, _ := procSetWindowsHookEx.Call(whKeyboardLL, kbCB, 0, 0)
	hook = h
}

func uninstall() {
	if hook != 0 {
		procUnhookWindowsHook.Call(hook)
		hook = 0
	}
}

func focusProc(hWinEventHook, event, hwnd, idObject, idChild, thread, ms uintptr) uintptr {
	uninstall()
	install()
	return 0
}

func pressed(vk uintptr) bool {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

func keyboardProc(code, wParam uintptr, lParam *kbdllhookstruct) uintptr {
	if code == 0 && lParam.VkCode == vkF11 {
		up := wParam == wmKeyUp || wParam == wmSysKeyUp
		mods := lParam.Flags&llkhfAltDown != 0 || pressed(0x11) || pressed(0x10) || pressed(0x5B) || pressed(0x5C) // Ctrl, Shift, Win
		fg, _, _ := procGetForegroundWindow.Call()
		swallow, toggle := dec.key(lParam.VkCode, up, mods, fg != 0 && winutil.OwnsWindow(fg))
		if toggle {
			mu.Lock()
			t := toggleFn
			mu.Unlock()
			if t != nil {
				go t()
			}
		}
		if swallow {
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, code, wParam, uintptr(unsafe.Pointer(lParam)))
	return r
}
