package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		left  string
		right string
		want  int
	}{
		{"v0.2.0", "v0.1.9", 1},
		{"v0.1.0", "v0.1.0", 0},
		{"v0.1.0-alpha.1", "v0.1.0-alpha.2", -1},
		{"v0.1.0", "v0.1.0-alpha.2", 1},
		{"v1.0.0-beta", "v1.0.0-alpha", 1},
	}

	for _, tt := range tests {
		if got := compareSemver(tt.left, tt.right); got != tt.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tt.left, tt.right, got, tt.want)
		}
	}
}

func TestNormalizeSemver(t *testing.T) {
	if got := normalizeSemver("0.1.0"); got != "v0.1.0" {
		t.Fatalf("expected normalized semver, got %q", got)
	}
	if got := normalizeSemver("not-a-version"); got != "" {
		t.Fatalf("expected invalid semver to return empty string, got %q", got)
	}
}

func TestPrivateBuildSkipsPublicUpdateRequest(t *testing.T) {
	info, err := NewApp().CheckForAppUpdate()
	if err != nil || info.Checked || info.Available || info.ReleaseURL != defaultReleaseURL {
		t.Fatal(info, err)
	}
}

func TestUpdateCheckRequiresPublicStableRelease(t *testing.T) {
	for _, test := range []struct {
		code      int
		body      string
		wantError bool
	}{
		{200, `{"tag_name":"v1.2.0","html_url":"https://example.net"}`, false},
		{404, `{}`, true},
		{200, `{"tag_name":"v1.2.0","draft":true}`, true},
		{200, `{"tag_name":"v1.2.0-rc.2"}`, true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(test.code); io.WriteString(w, test.body) }))
		info := AppUpdateInfo{CurrentVersion: "v1.1.0", ReleaseURL: defaultReleaseURL}
		err := info.fetch(server.Client(), server.URL)
		server.Close()
		if (err != nil) != test.wantError || info.Available == test.wantError {
			t.Fatal(info, err)
		}
		if !test.wantError && info.ReleaseURL != defaultReleaseURL+"/tag/v1.2.0" {
			t.Fatal(info)
		}
	}
}
