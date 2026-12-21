//go:build !windows

package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/options"
)

// The tray lives on Windows only; elsewhere closing the window quits as before.

func startDesktopTray(context.Context) {}

func stopDesktopTray() {}

func exitIfAlreadyRunning() bool { return false }

func singleInstanceLock() *options.SingleInstanceLock { return nil }

func (a *App) beforeClose(context.Context) bool { return false }
