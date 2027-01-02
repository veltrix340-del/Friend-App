package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"travel-backend/internal/appupdate"
	"travel-backend/internal/auth"
	"travel-backend/internal/config"
	"travel-backend/internal/database"
	"travel-backend/internal/expenses"
	"travel-backend/internal/journeys"
	"travel-backend/internal/messages"
	"travel-backend/internal/middleware"
	"travel-backend/internal/requests"
	"travel-backend/internal/social"
	"travel-backend/internal/users"
	"travel-backend/internal/vehicles"
	"travel-backend/migrations"
	"travel-backend/pkg/response"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cfg := config.Load()

	ctx := context.Background()
	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("db_connect_failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := database.RunMigrations(ctx, pool, migrations.Files); err != nil {
			slog.Error("migrations_failed", "err", err)
			os.Exit(1)
		}
	}

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authH := auth.NewHandler(pool, tokens)
	usrH := users.NewHandler(pool)
	vehH := vehicles.NewHandler(pool)
	jrnH := journeys.NewHandler(pool)
	reqH := requests.NewHandler(pool)
	msgH := messages.NewHandler(pool, cfg.PreAcceptMsgLimit)
	expH := expenses.NewHandler(pool)
	socH := social.NewHandler(pool)
	updH := appupdate.NewHandler()

	allowCreds := true
	for _, o := range cfg.AllowedOrigins {
		if o == "*" {
			allowCreds = false
			break
		}
	}

	r := chi.NewRouter()
	r.Use(chiMiddleware.Recoverer)
	r.Use(chiMiddleware.RealIP)
	r.Use(chiMiddleware.Timeout(30 * time.Second))
	r.Use(middleware.MaxBodySize(1 << 20)) // 1 MB limit
	r.Use(middleware.RateLimit(120, time.Minute))
	r.Use(middleware.RequestLogger)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "ngrok-skip-browser-warning"},
		AllowCredentials: allowCreds,
	}))

	webDist := filepath.Join("..", "travel-web", "dist")
	if _, err := os.Stat(filepath.Join(webDist, "index.html")); err == nil {
		fileServer := http.FileServer(http.Dir(webDist))
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(webDist, "index.html"))
		})
		r.Handle("/assets/*", fileServer)
	} else {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			response.JSON(w, http.StatusOK, map[string]string{
				"service": "Along API",
				"status":  "ok",
				"health":  "/health",
				"api":     "/api/v1",
			})
		})
	}

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			response.Error(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Direct APK download served with Android package headers (works over ngrok too)
	r.Get("/downloads/along-android.apk", updH.DownloadAPK)

	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/app/version", updH.Version)
		api.Route("/auth", func(a chi.Router) {
			a.Use(middleware.RateLimit(20, time.Minute))
			a.Post("/register", authH.Register)
			a.Post("/login", authH.Login)
			a.Post("/verify-otp", authH.VerifyOTP)
			a.Post("/refresh", authH.Refresh)
			a.Post("/logout", authH.Logout)
		})

		api.Group(func(p chi.Router) {
			p.Use(middleware.Authenticate(tokens))

			// Users & Profiles
			p.Get("/users/me", usrH.Me)
			p.Put("/users/me", usrH.UpdateMe)
			p.Get("/users/{id}", usrH.Get)

			// Vehicles
			p.Post("/vehicles", vehH.Create)
			p.Get("/vehicles", vehH.List)
			p.Delete("/vehicles/{id}", vehH.Delete)

			// Journeys
			p.Post("/journeys", jrnH.Create)
			p.Get("/journeys", jrnH.Discover)
			p.Get("/journeys/mine", jrnH.Mine)
			p.Get("/journeys/{id}", jrnH.Get)
			p.Delete("/journeys/{id}", jrnH.Cancel)
			p.Post("/journeys/{id}/start", jrnH.Start)
			p.Post("/journeys/{id}/complete", jrnH.Complete)
			p.Post("/journeys/{id}/reviews", socH.CreateReview)

			// Requests
			p.Post("/journeys/{id}/requests", reqH.Create)
			p.Get("/requests/sent", reqH.ListSent)
			p.Get("/requests/received", reqH.ListReceived)
			p.Post("/requests/{id}/accept", reqH.Accept)
			p.Post("/requests/{id}/reject", reqH.Reject)
			p.Post("/requests/{id}/cancel", reqH.Cancel)

			// Limited Messaging
			p.Get("/requests/{id}/messages", msgH.List)
			p.Post("/requests/{id}/messages", msgH.Send)

			// Expenses & Payments
			p.Post("/journeys/{id}/expenses", expH.Create)
			p.Get("/journeys/{id}/expenses", expH.ListByJourney)
			p.Post("/expenses/{id}/approve", expH.Approve)
			p.Post("/expenses/{id}/dispute", expH.Dispute)
			p.Post("/expense-shares/{id}/payments", expH.RecordPayment)
			p.Post("/payments/{id}/confirm", expH.ConfirmPayment)
			p.Get("/journeys/{id}/payments", expH.ListPaymentsByJourney)

			// Social, Safety & Notifications
			p.Post("/connections", socH.SendConnection)
			p.Get("/connections", socH.ListConnections)
			p.Post("/connections/{id}/accept", socH.RespondConnection(true))
			p.Post("/connections/{id}/reject", socH.RespondConnection(false))
			p.Post("/safety/block", socH.BlockUser)
			p.Post("/safety/report", socH.ReportUser)
			p.Get("/notifications", socH.ListNotifications)
			p.Post("/notifications/{id}/read", socH.MarkNotificationRead)
		})
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("server_starting", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server_failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	slog.Info("server_stopped")
}
