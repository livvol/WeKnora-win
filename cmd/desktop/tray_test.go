//go:build !bindings

package main

import (
	"context"
	"encoding/binary"
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func resetTrayState(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		trayReady.Store(false)
		trayQuitRequested.Store(false)
		desktopCtx.Store(nil)
	})
}

func TestShouldHideOnClose(t *testing.T) {
	resetTrayState(t)

	cases := []struct {
		name        string
		ready       bool
		quitRequest bool
		want        bool
	}{
		{"no tray yet, closing quits", false, false, false},
		{"tray ready, closing hides", true, false, true},
		{"quit requested, closing quits", true, true, false},
		{"quit before tray ready, closing quits", false, true, false},
	}
	for _, tc := range cases {
		trayReady.Store(tc.ready)
		trayQuitRequested.Store(false)
		if tc.quitRequest {
			markDesktopQuit()
		}
		require.Equal(t, tc.want, shouldHideOnClose(), tc.name)
	}
}

func TestDesktopContextPublishing(t *testing.T) {
	resetTrayState(t)

	require.Nil(t, currentDesktopContext())

	ctx := context.WithValue(context.Background(), struct{}{}, "wails")
	storeDesktopContext(ctx)
	require.Equal(t, ctx, currentDesktopContext())
}

func TestSingleInstanceLockIsWindowsOnly(t *testing.T) {
	lock := singleInstanceLock()
	if runtime.GOOS != "windows" {
		require.Nil(t, lock, "single-instance behaviour is part of the Windows tray feature")
		return
	}
	require.NotNil(t, lock)
	// exitIfAlreadyRunning mirrors these names from Wails' single_instance.go,
	// so changing the id breaks waking the running instance.
	require.Equal(t, "weknora-lite-desktop", lock.UniqueId)
	require.NotNil(t, lock.OnSecondInstanceLaunch, "second launch must restore the existing window")
}

func TestTrayIconIsIcoCopyOfFrontendFavicon(t *testing.T) {
	trayIcon, err := os.ReadFile("assets/tray.ico")
	require.NoError(t, err)

	// assets/tray.ico must stay a copy of the app favicon; refresh it if this fails.
	favicon, err := os.ReadFile("../../frontend/public/favicon.ico")
	require.NoError(t, err)
	require.Equal(t, favicon, trayIcon, "assets/tray.ico drifted from frontend/public/favicon.ico")

	// LoadImage needs ICO frames it can decode: 16x16 and 32x32, 32bpp, BMP/DIB
	// payloads (not PNG-compressed frames). systray picks the 32px frame via
	// LR_DEFAULTSIZE and only logs failures, so a bad frame means a blank icon.
	require.GreaterOrEqual(t, len(trayIcon), 6)
	require.Equal(t, []byte{0, 0, 1, 0}, trayIcon[:4], "not ICO data")
	count := int(binary.LittleEndian.Uint16(trayIcon[4:6]))
	require.GreaterOrEqual(t, len(trayIcon), 6+16*count)

	var saw16, saw32 bool
	for i := 0; i < count; i++ {
		entry := trayIcon[6+16*i : 6+16*(i+1)]
		width, height := int(entry[0]), int(entry[1]) // 0 means 256
		bpp := int(binary.LittleEndian.Uint16(entry[6:8]))
		size := binary.LittleEndian.Uint32(entry[8:12])
		offset := binary.LittleEndian.Uint32(entry[12:16])
		require.GreaterOrEqual(t, size, uint32(4), "entry %d has no image data", i)
		require.LessOrEqual(t, uint64(offset)+uint64(size), uint64(len(trayIcon)), "entry %d is truncated", i)
		if bpp != 32 || width != height {
			continue
		}
		switch width {
		case 16, 32:
			require.Equal(t, uint32(40), binary.LittleEndian.Uint32(trayIcon[offset:offset+4]),
				"entry %d is not a BMP/DIB frame (PNG-compressed frames break LoadImage)", i)
			if width == 16 {
				saw16 = true
			} else {
				saw32 = true
			}
		}
	}
	require.True(t, saw16, "missing 16x16 32bpp frame")
	require.True(t, saw32, "missing 32x32 32bpp frame")
}
