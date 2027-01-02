package config

import (
	"bufio"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env               string
	Port              string
	DatabaseURL       string
	JWTSecret         string
	AccessTokenTTL    time.Duration
	RefreshTokenTTL   time.Duration
	PreAcceptMsgLimit int
	AllowedOrigins    []string
	AutoMigrate       bool
}

func Load() Config {
	loadDotEnv(".env")

	accessMin, _ := strconv.Atoi(getenv("ACCESS_TOKEN_TTL_MIN", "30"))
	refreshDays, _ := strconv.Atoi(getenv("REFRESH_TOKEN_TTL_DAYS", "30"))
	msgLimit, _ := strconv.Atoi(getenv("PRE_ACCEPT_MSG_LIMIT", "10"))
	originsRaw := strings.Split(getenv("ALLOWED_ORIGINS", "*"), ",")
	origins := make([]string, 0, len(originsRaw))
	for _, o := range originsRaw {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	env := getenv("ENV", "development")
	secret := getenv("JWT_SECRET", "dev-only-change-in-production")
	if env == "production" && (secret == "dev-only-change-in-production" || len(secret) < 32) {
		slog.Error("insecure_jwt_secret", "msg", "set JWT_SECRET to at least 32 random characters in production")
		os.Exit(1)
	}

	return Config{
		Env:               env,
		Port:              getenv("PORT", "8080"),
		DatabaseURL:       getenv("DATABASE_URL", "postgres://travel:travel@127.0.0.1:5432/travel_db?sslmode=disable"),
		JWTSecret:         secret,
		AccessTokenTTL:    time.Duration(accessMin) * time.Minute,
		RefreshTokenTTL:   time.Duration(refreshDays) * 24 * time.Hour,
		PreAcceptMsgLimit: msgLimit,
		AllowedOrigins:    origins,
		AutoMigrate:       strings.ToLower(getenv("AUTO_MIGRATE", "true")) != "false",
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv loads key=value pairs from .env if present without overriding existing env vars.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}
