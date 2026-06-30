package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"movie-reservation-system/internal/config"
	"movie-reservation-system/internal/database"
	"movie-reservation-system/internal/handler"
	"movie-reservation-system/internal/middleware"
	"movie-reservation-system/internal/model"
	"movie-reservation-system/internal/repository"
	"movie-reservation-system/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	db, err := database.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	if err := model.AutoMigrate(context.Background(), db); err != nil {
		log.Fatalf("auto-migrate database: %v", err)
	}

	router := buildRouter(cfg, db)
	address := ":" + cfg.Port

	log.Printf("movie reservation API listening on %s", address)
	if err := http.ListenAndServe(address, router); err != nil {
		log.Fatalf("start server: %v", err)
	}
}

func buildRouter(cfg *config.Config, db *gorm.DB) http.Handler {
	router := chi.NewRouter()
	userRepository := repository.NewGormUserRepository(db)
	authService := service.NewAuthService(
		userRepository,
		repository.NewGormRefreshTokenRepository(db),
		cfg.JWTSecret,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
	)
	authHandler := handler.NewAuthHandler(authService)
	theaterService := service.NewTheaterService(repository.NewGormTheaterRepository(db))
	movieService := service.NewMovieService(repository.NewGormMovieRepository(db))
	showtimeService := service.NewShowtimeService(repository.NewGormShowtimeRepository(db))
	reservationService := service.NewReservationService(repository.NewGormReservationRepository(db))
	reportService := service.NewReportService(repository.NewGormReportRepository(db))
	adminUserService := service.NewAdminUserService(userRepository)
	adminHandler := handler.NewAdminHandler(theaterService, movieService, adminUserService)
	movieHandler := handler.NewMovieHandler(movieService)
	showtimeHandler := handler.NewShowtimeHandler(showtimeService)
	reservationHandler := handler.NewReservationHandler(reservationService)
	reportHandler := handler.NewReportHandler(reportService)

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	router.Route("/auth", func(r chi.Router) {
		authHandler.RegisterRoutes(r, middleware.JWTAuth(cfg.JWTSecret))
	})

	movieHandler.RegisterPublicRoutes(router)
	showtimeHandler.RegisterMovieRoutes(router)

	router.Group(func(r chi.Router) {
		r.Use(middleware.JWTAuth(cfg.JWTSecret))

		r.Route("/showtimes", func(r chi.Router) {
			showtimeHandler.RegisterUserRoutes(r)
		})
		reservationHandler.RegisterUserRoutes(r)
	})

	router.Route("/admin", func(r chi.Router) {
		r.Use(middleware.JWTAuth(cfg.JWTSecret))
		r.Use(middleware.RequireAdmin)
		adminHandler.RegisterRoutes(r)
		showtimeHandler.RegisterAdminRoutes(r)
		reportHandler.RegisterRoutes(r)
	})

	return router
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
