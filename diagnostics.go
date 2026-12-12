package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

type DiagnosticsInfo struct {
	LogPath       string `json:"logPath"`
	LogDir        string `json:"logDir"`
	PrivacyNotice string `json:"privacyNotice"`
}

type DiagnosticsManager struct {
	mu      sync.Mutex
	logPath string
	logger  *log.Logger
}

func newDiagnosticsManager() *DiagnosticsManager {
	logPath, err := defaultLogPath()
	if err != nil {
		return &DiagnosticsManager{
			logger: log.New(os.Stderr, "", 0),
		}
	}

	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return &DiagnosticsManager{
			logPath: logPath,
			logger:  log.New(os.Stderr, "", 0),
		}
	}

	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return &DiagnosticsManager{
			logPath: logPath,
			logger:  log.New(os.Stderr, "", 0),
		}
	}

	return &DiagnosticsManager{
		logPath: logPath,
		logger:  log.New(file, "", 0),
	}
}

func defaultLogPath() (string, error) {
	switch goruntime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Logs", "tbl", "app.log"), nil
	case "windows":
		configDir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(configDir, "tbl", "logs", "app.log"), nil
	default:
		if stateDir := os.Getenv("XDG_STATE_HOME"); stateDir != "" {
			return filepath.Join(stateDir, "tbl", "app.log"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "state", "tbl", "app.log"), nil
	}
}

func (d *DiagnosticsManager) LogPath() string {
	if d == nil {
		return ""
	}
	return d.logPath
}

func (d *DiagnosticsManager) Log(level, scope, message string) {
	if d == nil || d.logger == nil {
		return
	}

	line := fmt.Sprintf(
		"%s [%s] %s %s",
		time.Now().Format(time.RFC3339),
		strings.ToUpper(strings.TrimSpace(level)),
		strings.TrimSpace(scope),
		strings.TrimSpace(message),
	)

	d.mu.Lock()
	defer d.mu.Unlock()
	d.logger.Println(line)
}

func (d *DiagnosticsManager) LogError(scope string, err error, details string) {
	if err == nil {
		return
	}
	message := err.Error()
	if details != "" {
		message = message + " | " + details
	}
	d.Log("error", scope, message)
}

func (d *DiagnosticsManager) Recover(scope string) {
	if recovered := recover(); recovered != nil {
		d.Log("panic", scope, fmt.Sprintf("%v\n%s", recovered, debug.Stack()))
		panic(recovered)
	}
}

func (d *DiagnosticsManager) OpenDirectory() error {
	if d == nil || d.logPath == "" {
		return errors.New("log path unavailable")
	}

	dir := filepath.Dir(d.logPath)
	var cmd *exec.Cmd
	switch goruntime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

func (a *App) logError(scope string, err error, details string) {
	if a == nil || a.diagnostics == nil {
		return
	}
	a.diagnostics.LogError(scope, err, details)
}

func (a *App) recoverPanic(scope string) {
	if a == nil || a.diagnostics == nil {
		return
	}
	a.diagnostics.Recover(scope)
}

func (a *App) GetDiagnosticsInfo() DiagnosticsInfo {
	logPath := ""
	logDir := ""
	if a.diagnostics != nil {
		logPath = a.diagnostics.LogPath()
		if logPath != "" {
			logDir = filepath.Dir(logPath)
		}
	}

	return DiagnosticsInfo{
		LogPath: logPath,
		LogDir:  logDir,
		PrivacyNotice: "Fehlerprotokolle bleiben lokal auf diesem Geraet. Es wird kein externes Crash-Reporting " +
			"ohne spaetere explizite Zustimmung verschickt.",
	}
}

func (a *App) BuildDiagnosticsReport() string {
	info := a.GetDiagnosticsInfo()
	filePath := ""
	format := ""
	if a != nil {
		a.mu.RLock()
		defer a.mu.RUnlock()
		filePath = a.filename
		format = string(a.currentFormat)
	}

	var builder strings.Builder
	builder.WriteString("tbl Diagnosebericht\n")
	builder.WriteString(fmt.Sprintf("Zeit: %s\n", time.Now().Format(time.RFC3339)))
	builder.WriteString(fmt.Sprintf("Version: %s\n", appVersion))
	builder.WriteString(fmt.Sprintf("Commit: %s\n", appCommit))
	builder.WriteString(fmt.Sprintf("Datei: %s\n", filePath))
	builder.WriteString(fmt.Sprintf("Format: %s\n", format))
	builder.WriteString(fmt.Sprintf("Log-Datei: %s\n", info.LogPath))
	builder.WriteString("\nHinweis:\n")
	builder.WriteString(info.PrivacyNotice)
	return builder.String()
}

func (a *App) OpenDiagnosticsDirectory() error {
	if a == nil || a.diagnostics == nil {
		return errors.New("diagnostics unavailable")
	}
	return a.diagnostics.OpenDirectory()
}

func (a *App) LogFrontendError(scope, message, details string) {
	fullMessage := message
	if details != "" {
		fullMessage = fullMessage + " | " + details
	}
	if a != nil && a.diagnostics != nil {
		a.diagnostics.Log("error", "frontend."+scope, fullMessage)
	}
}
