package appupdate

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionEndpointBuildsFullURL(t *testing.T) {
	dir := t.TempDir()
	vf := filepath.Join(dir, "version.json")
	if err := os.WriteFile(vf, []byte(`{"latest_version":"1.2.0","latest_build":5,"apk_url":"/downloads/along-android.apk","notes":"New features"}`), 0644); err != nil {
		t.Fatal(err)
	}
	h := &Handler{versionFile: vf}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/app/version", nil)
	req.Host = "api.example.com"
	rec := httptest.NewRecorder()
	h.Version(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var got VersionInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.LatestVersion != "1.2.0" || got.LatestBuild != 5 {
		t.Fatalf("unexpected version info: %+v", got)
	}
	if got.APKURL != "https://api.example.com/downloads/along-android.apk" {
		t.Fatalf("unexpected apk_url: %s", got.APKURL)
	}
}

