package main

const defaultReleaseURL = "https://github.com/Rasalas/tbl/releases"

var (
	appVersion = "dev"
	appCommit  = "local"
)

type AppReleaseInfo struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	ReleaseURL string `json:"releaseURL"`
	IsDev      bool   `json:"isDev"`
}

func (a *App) GetAppReleaseInfo() AppReleaseInfo {
	version := appVersion
	if version == "" {
		version = "dev"
	}

	commit := appCommit
	if commit == "" {
		commit = "local"
	}

	url := defaultReleaseURL
	if repositoryName.MatchString(updateRepository) {
		url = "https://github.com/" + updateRepository + "/releases"
	}
	return AppReleaseInfo{
		Version:    version,
		Commit:     commit,
		ReleaseURL: url,
		IsDev:      version == "dev",
	}
}
