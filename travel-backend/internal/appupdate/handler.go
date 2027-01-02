package appupdate

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"travel-backend/pkg/response"
)

type VersionInfo struct {
	LatestVersion string `json:"latest_version"`
	LatestBuild   int    `json:"latest_build"`
	APKURL        string `json:"apk_url"`
	Notes         string `json:"notes"`
	Force         bool   `json:"force"`
}

type Handler struct {
	versionFile string
	apkPaths    []string
}

func NewHandler() *Handler {
	return &Handler{
		versionFile: filepath.Join("downloads", "version.json"),
		apkPaths: []string{
			filepath.Join("downloads", "along-android.apk"),
			filepath.Join("..", "travel-web", "public", "downloads", "along-android.apk"),
		},
	}
}

func (h *Handler) Version(w http.ResponseWriter, r *http.Request) {
	info := VersionInfo{
		LatestVersion: "1.0.0",
		LatestBuild:   1,
		APKURL:        "/downloads/along-android.apk",
		Notes:         "",
		Force:         false,
	}

	if raw, err := os.ReadFile(h.versionFile); err == nil {
		_ = json.Unmarshal(raw, &info)
	}

	// Build a full download URL automatically when apk_url is relative
	if strings.HasPrefix(info.APKURL, "/") {
		scheme := "https"
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		} else if r.TLS == nil && (strings.HasPrefix(r.Host, "127.0.0.1") || strings.HasPrefix(r.Host, "localhost")) {
			scheme = "http"
		}
		info.APKURL = scheme + "://" + r.Host + info.APKURL
	}

	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, http.StatusOK, info)
}

func (h *Handler) DownloadAPK(w http.ResponseWriter, r *http.Request) {
	var found string
	for _, p := range h.apkPaths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			found = p
			break
		}
	}
	if found == "" {
		response.Error(w, http.StatusNotFound, "APK file not uploaded yet")
		return
	}

	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="along-android.apk"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, found)
}

