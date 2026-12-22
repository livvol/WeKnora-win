package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// stdLogFile owns the file the standard library logger writes to. It stays
// open for the process lifetime; tests close it through resetDesktopLogging.
var stdLogFile *os.File

// configureWindowsDesktopLogging gives the packaged Windows app a log file out
// of the box. The desktop binary is linked as a GUI app (no console), so stdout
// is discarded and a panic would otherwise leave no trace. An explicit LOG_PATH
// or LOG_LEVEL (environment or .env) always wins; keeping the default under
// %LOCALAPPDATA% means logs survive a failed data-directory move and can explain
// it. The default level is info so document and message previews are not
// written to disk by a debug default.
func configureWindowsDesktopLogging() {
	root, err := windowsDesktopDataRoot()
	if err != nil {
		return
	}
	logDir := filepath.Join(root, "logs")
	if strings.TrimSpace(os.Getenv("LOG_PATH")) == "" {
		_ = os.Setenv("LOG_PATH", filepath.Join(logDir, "weknora.log"))
	}
	if strings.TrimSpace(os.Getenv("LOG_LEVEL")) == "" {
		_ = os.Setenv("LOG_LEVEL", "info")
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return
	}
	// go-webview2 reports diagnostics (including the ignored MoveFocus
	// failure) through the standard log package, which also goes nowhere in the
	// -H windowsgui build. Give it its own file: weknora.log is rotated by
	// renaming, which a plain *os.File handle would not follow.
	file, err := os.OpenFile(filepath.Join(logDir, "webview2.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	stdLogFile = file
	log.SetOutput(file)
}
