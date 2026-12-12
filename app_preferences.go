package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type AppPreferences struct {
	PreferredDelimiter string `json:"preferredDelimiter"`
	PreferredEncoding  string `json:"preferredEncoding"`
	LastOpenDirectory  string `json:"lastOpenDirectory"`
	WindowWidth        int    `json:"windowWidth"`
	WindowHeight       int    `json:"windowHeight"`
	ShowFileInspector  bool   `json:"showFileInspector"`
}

func defaultPreferences() AppPreferences {
	return AppPreferences{
		PreferredDelimiter: "auto",
		PreferredEncoding:  "utf-8",
		ShowFileInspector:  true,
	}
}

func appConfigDir() (string, error) {
	configDir, err := userConfigDirFunc()
	if err != nil {
		return "", fmt.Errorf("resolve config dir: %w", err)
	}

	appDir := filepath.Join(configDir, "tbl")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	return appDir, nil
}

func preferencesConfigPath() (string, error) {
	appDir, err := appConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(appDir, "preferences.json"), nil
}

func loadPreferencesFromDisk() (AppPreferences, error) {
	configPath, err := preferencesConfigPath()
	if err != nil {
		return defaultPreferences(), err
	}

	content, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return defaultPreferences(), nil
	}
	if err != nil {
		return defaultPreferences(), fmt.Errorf("read preferences: %w", err)
	}

	prefs := defaultPreferences()
	if err := json.Unmarshal(content, &prefs); err != nil {
		return defaultPreferences(), fmt.Errorf("parse preferences: %w", err)
	}
	if prefs.PreferredDelimiter == "" {
		prefs.PreferredDelimiter = "auto"
	}
	if prefs.PreferredEncoding == "" {
		prefs.PreferredEncoding = "utf-8"
	}
	return prefs, nil
}

func savePreferencesToDisk(prefs AppPreferences) error {
	configPath, err := preferencesConfigPath()
	if err != nil {
		return err
	}

	content, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal preferences: %w", err)
	}
	content = append(content, '\n')
	if err := os.WriteFile(configPath, content, 0o600); err != nil {
		return fmt.Errorf("write preferences: %w", err)
	}
	return nil
}

func (a *App) loadPreferences() error {
	prefs, err := loadPreferencesFromDisk()
	if err != nil {
		return err
	}
	a.preferences = prefs
	return nil
}

func (a *App) GetPreferences() AppPreferences {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.preferences
}

func (a *App) SavePreferences(prefs AppPreferences) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.storePreferences(prefs)
}
func (a *App) storePreferences(prefs AppPreferences) error {
	if prefs.PreferredDelimiter == "" {
		prefs.PreferredDelimiter = "auto"
	}
	if prefs.PreferredEncoding == "" {
		prefs.PreferredEncoding = "utf-8"
	}
	a.preferences = prefs
	return savePreferencesToDisk(prefs)
}

func (a *App) updateLastOpenDirectory(path string) error {
	if path == "" {
		return nil
	}
	next := a.preferences
	next.LastOpenDirectory = filepath.Dir(path)
	return a.storePreferences(next)
}
