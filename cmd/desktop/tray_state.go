package main

import (
	"context"
	"sync/atomic"
)

var (
	// trayReady is set once the notification-area icon exists, so closing the
	// window only hides it when there is something to restore it from.
	trayReady atomic.Bool
	// trayQuitRequested is a one-way latch: once quitting has been requested,
	// closing the window quits instead of hiding.
	trayQuitRequested atomic.Bool
	// desktopCtx holds the Wails context once startup has stored it, so the
	// tray and second-instance goroutines never read App.ctx unsynchronised.
	desktopCtx atomic.Pointer[context.Context]
)

// storeDesktopContext publishes the Wails context for off-thread callers.
func storeDesktopContext(ctx context.Context) {
	desktopCtx.Store(&ctx)
}

// currentDesktopContext returns the Wails context, or nil before startup.
func currentDesktopContext() context.Context {
	if p := desktopCtx.Load(); p != nil {
		return *p
	}
	return nil
}

// shouldHideOnClose reports whether closing the window should hide it to the
// tray instead of quitting.
func shouldHideOnClose() bool {
	return trayReady.Load() && !trayQuitRequested.Load()
}

// markDesktopQuit latches quit before a non-close shutdown path: the tray menu,
// the updater and the signal handler all call it, because runtime.Quit also runs
// OnBeforeClose.
func markDesktopQuit() {
	trayQuitRequested.Store(true)
}
