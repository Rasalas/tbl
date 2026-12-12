package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Set only for builds with a publicly readable release feed.
var updateRepository string

var repositoryName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

type AppUpdateInfo struct {
	Checked        bool   `json:"checked"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	ReleaseURL     string `json:"releaseURL"`
	PublishedAt    string `json:"publishedAt"`
	Available      bool   `json:"available"`
	Error          string `json:"error"`
}

type githubLatestRelease struct {
	TagName     string    `json:"tag_name"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

func (a *App) CheckForAppUpdate() (AppUpdateInfo, error) {
	info := AppUpdateInfo{CurrentVersion: appVersion, ReleaseURL: a.GetAppReleaseInfo().ReleaseURL}
	if !repositoryName.MatchString(updateRepository) {
		return info, nil
	}
	info.Checked = true
	client := &http.Client{Timeout: 5 * time.Second}
	endpoint := "https://api.github.com/repos/" + updateRepository + "/releases/latest"
	if err := info.fetch(client, endpoint); err != nil {
		a.logError("release.check_update", err, "")
		info.Error = err.Error()
	}
	// Wails drops the return value for a non-nil error. Keep the error visible
	// in settings, including when the app is offline.
	return info, nil
}

func (info *AppUpdateInfo) fetch(client *http.Client, endpoint string) error {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tbl-update-check")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("Kein öffentliches Release unter %s gefunden", info.ReleaseURL)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub: %s", resp.Status)
	}
	var release githubLatestRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return err
	}
	latest := normalizeSemver(release.TagName)
	if latest == "" || release.Draft || release.Prerelease || semver.Prerelease(latest) != "" {
		return fmt.Errorf("Keine gültige stabile Version gefunden")
	}
	info.LatestVersion = strings.TrimSpace(release.TagName)
	info.ReleaseURL += "/tag/" + info.LatestVersion
	if !release.PublishedAt.IsZero() {
		info.PublishedAt = release.PublishedAt.Format(time.RFC3339)
	}
	current := normalizeSemver(info.CurrentVersion)
	info.Available = current != "" && compareSemver(latest, current) > 0
	return nil
}

func normalizeSemver(raw string) string {
	value := strings.TrimSpace(raw)
	if !strings.HasPrefix(value, "v") {
		value = "v" + value
	}
	if !semver.IsValid(value) {
		return ""
	}
	return value
}

func compareSemver(left, right string) int {
	return semver.Compare(left, right)
}
