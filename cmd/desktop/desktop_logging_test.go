package main

import (
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// resetDesktopLogging restores the standard logger and closes the file the
// helper opened, so the temp dir can be removed on Windows.
func resetDesktopLogging(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		if stdLogFile != nil {
			_ = stdLogFile.Close()
			stdLogFile = nil
		}
	})
}

func TestConfigureWindowsDesktopLoggingDefaultsUnderLocalAppData(t *testing.T) {
	localAppData := t.TempDir()
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("LOG_PATH", "")
	t.Setenv("LOG_LEVEL", "")
	resetDesktopLogging(t)

	configureWindowsDesktopLogging()

	logDir := filepath.Join(localAppData, desktopInstallDirName, "logs")
	require.Equal(t, filepath.Join(logDir, "weknora.log"), os.Getenv("LOG_PATH"))
	require.Equal(t, "info", os.Getenv("LOG_LEVEL"))

	log.Println("webview2 probe")
	body, err := os.ReadFile(filepath.Join(logDir, "webview2.log"))
	require.NoError(t, err)
	require.Contains(t, string(body), "webview2 probe")
}

func TestConfigureWindowsDesktopLoggingKeepsExplicitPath(t *testing.T) {
	localAppData := t.TempDir()
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("LOG_PATH", `D:\logs\custom.log`)
	t.Setenv("LOG_LEVEL", "debug")
	resetDesktopLogging(t)

	configureWindowsDesktopLogging()

	require.Equal(t, `D:\logs\custom.log`, os.Getenv("LOG_PATH"))
	require.Equal(t, "debug", os.Getenv("LOG_LEVEL"))
}
