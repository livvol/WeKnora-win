//go:build windows

package main

import (
	"context"
	"crypto/md5"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/energye/systray"
	"golang.org/x/sys/windows"

	"github.com/wailsapp/wails/v2/pkg/options"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	wmCopyData = 0x004A
	// singleInstanceID matches the UniqueId passed to Wails' SingleInstanceLock
	// and the names Wails derives from it in internal/frontend/desktop/windows/
	// single_instance.go (v2.12.0): mutex "wails-app-<id>sim", hidden window
	// class "wails-app-<id>-sic"/"wails-app-<id>-siw", JSON SecondInstanceData
	// over WM_COPYDATA with dwData 1542.
	singleInstanceID          = "weknora-lite-desktop"
	wailsSingleInstanceDataID = 1542
	// earlyInstanceMutex is separate from Wails' own mutex: holding Wails' mutex
	// before wails.Run would make Wails skip creating its event window, which is
	// what delivers OnSecondInstanceLaunch later.
	earlyInstanceMutex = "WeKnoraLiteDesktop-early-instance"
)

// tray.ico is frontend/public/favicon.ico (16x16 + 32x32, 32bpp). Windows
// loads notification-area icons from ICO data, so PNG bytes would not do.
// systray asks LoadImage for LR_DEFAULTSIZE (32px at 96 DPI), so the shell
// scales that down to the notification-area size.
//
//go:embed assets/tray.ico
var trayIconICO []byte

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procFindWindowW  = user32.NewProc("FindWindowW")
	procSendMessageW = user32.NewProc("SendMessageW")

	trayExited   = make(chan struct{})
	trayExitOnce sync.Once
)

type copyDataStruct struct {
	dwData uintptr
	cbData uint32
	lpData uintptr
}

// exitIfAlreadyRunning is the early half of the single-instance lock. Wails
// acquires its own lock inside wails.Run, but by then main() has already
// opened the database, run migrations and started the HTTP listener; a user
// double-clicking the shortcut during that startup would launch a second
// process against the same SQLite file (and a dirty-schema recovery by the
// newcomer can corrupt the first instance's migration). Probing before any of
// that work and handing the launch to the running instance avoids it.
//
// Returns true when another instance owns the lock and this process must exit.
func exitIfAlreadyRunning() bool {
	name, _ := windows.UTF16PtrFromString(earlyInstanceMutex)
	handle, err := windows.CreateMutex(nil, false, name)
	if err != windows.ERROR_ALREADY_EXISTS {
		// Kept open for the lifetime of this process; the kernel releases it on exit.
		return false
	}
	if handle != 0 {
		windows.CloseHandle(handle)
	}

	// Wake the running instance the same way Wails' own lock does. If its
	// Wails window does not exist yet, the first launch will show its window
	// by itself (StartHidden is false), so exiting is still correct.
	classPtr, _ := windows.UTF16PtrFromString("wails-app-" + singleInstanceID + "-sic")
	titlePtr, _ := windows.UTF16PtrFromString("wails-app-" + singleInstanceID + "-siw")
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), uintptr(unsafe.Pointer(titlePtr)))
	if hwnd != 0 {
		payload := options.SecondInstanceData{Args: os.Args[1:]}
		payload.WorkingDirectory, _ = os.Getwd()
		if b, err := json.Marshal(payload); err == nil {
			// UTF16FromString includes the terminating NUL, matching Wails.
			if u, err := windows.UTF16FromString(string(b)); err == nil {
				cds := copyDataStruct{
					dwData: wailsSingleInstanceDataID,
					cbData: uint32(len(u) * 2),
					lpData: uintptr(unsafe.Pointer(&u[0])),
				}
				procSendMessageW.Call(hwnd, wmCopyData, 0, uintptr(unsafe.Pointer(&cds)))
				runtime.KeepAlive(u)
			}
		}
	}
	return true
}

// singleInstanceLock keeps a second launch from starting another process (with
// another tray icon and another backend on the same SQLite file). Wails hands
// the second launch to this instance and exits the newcomer; we surface the
// existing window instead. Windows only: elsewhere the app behaves as before.
func singleInstanceLock() *options.SingleInstanceLock {
	return &options.SingleInstanceLock{
		UniqueId: singleInstanceID,
		OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			showMainWindowFromTray()
		},
	}
}

// startDesktopTray puts WeKnora Lite in the Windows notification area.
// Closing the window then hides it; the tray menu restores or quits.
func startDesktopTray(ctx context.Context) {
	storeDesktopContext(ctx)

	// systray caches the ICO at a fixed %TEMP% path derived from its md5 and
	// reuses the file whenever it exists; a copy truncated by a killed run
	// would make LoadImage fail on every launch (SetIcon only logs errors) and
	// leave a blank tray icon. Drop any leftover so SetIcon rewrites it.
	_ = os.Remove(trayIconTempPath())

	// Click handlers go in before Run: systray publishes the icon before it
	// calls onReady and reads these from the window proc without a lock, so
	// installing them later races and can drop the first click.
	systray.SetOnClick(func(systray.IMenu) { showMainWindowFromTray() })
	systray.SetOnDClick(func(systray.IMenu) { showMainWindowFromTray() })

	go func() {
		// systray.Run creates the tray window and pumps its messages on
		// this goroutine's OS thread, so pin it there.
		runtime.LockOSThread()
		systray.Run(onTrayReady, func() {
			trayExitOnce.Do(func() { close(trayExited) })
		})
	}()
}

func onTrayReady() {
	systray.SetIcon(trayIconICO)
	systray.SetTooltip("WeKnora Lite")

	mShow := systray.AddMenuItem("Show WeKnora Lite", "Show the WeKnora Lite window")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit WeKnora Lite", "Quit WeKnora Lite")
	mShow.Click(func() { showMainWindowFromTray() })
	mQuit.Click(func() { quitFromTray() })

	// Only now is there an icon to restore the window from; before this point
	// closing the window must still quit rather than hide it forever.
	trayReady.Store(true)
}

func showMainWindowFromTray() {
	ctx := currentDesktopContext()
	if ctx == nil {
		return
	}
	// WindowShow already restores a minimised window. Calling WindowUnminimise
	// on top of it would un-maximise a maximised window (SC_RESTORE) and block
	// the tray thread on a cross-thread SendMessage.
	wailsruntime.WindowShow(ctx)
}

func quitFromTray() {
	ctx := currentDesktopContext()
	if ctx == nil {
		return
	}
	markDesktopQuit()
	wailsruntime.Quit(ctx)
}

// beforeClose is Wails' OnBeforeClose hook: returning true keeps the window
// open. While a tray icon exists, closing the window only hides it.
func (a *App) beforeClose(ctx context.Context) bool {
	if !shouldHideOnClose() {
		return false
	}
	wailsruntime.WindowHide(ctx)
	return true
}

// trayIconTempPath mirrors systray's icon file cache (iconBytesToFilePath in
// systray_windows.go: md5 of the bytes under %TEMP%), so leftovers can be
// removed before SetIcon and after quit. Keep in sync with systray v1.0.3.
func trayIconTempPath() string {
	sum := md5.Sum(trayIconICO)
	return filepath.Join(os.TempDir(), "systray_temp_icon_"+hex.EncodeToString(sum[:]))
}

// stopDesktopTray removes the icon as the app shuts down. It waits (briefly)
// for the tray message loop to process WM_CLOSE and delete the icon, so the
// process does not exit leaving a ghost icon in the notification area.
func stopDesktopTray() {
	systray.Quit()
	select {
	case <-trayExited:
	case <-time.After(500 * time.Millisecond):
	}
	_ = os.Remove(trayIconTempPath())
}
