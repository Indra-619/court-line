package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"time"
	_ "time/tzdata" // the runtime image has no zoneinfo

	"github.com/gin-gonic/gin"

	"github.com/Indra-619/court-line/backend/internal/database"
	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/infrastructure"
	"github.com/Indra-619/court-line/backend/internal/middleware"
	"github.com/Indra-619/court-line/backend/internal/routes"
	"github.com/Indra-619/court-line/backend/pkg/config"
)

func main() {
	// Structured logs: one JSON object per line, which audit entries rely on.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// Gin defaults to debug mode, which logs every route and request detail.
	// Use release mode unless GIN_MODE explicitly asks for something else.
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Validate required configuration before anything else starts
	config.MustLoad()

	// Booking dates and times are venue-local; containers default to UTC.
	zone := os.Getenv("APP_TIMEZONE")
	if zone == "" {
		zone = "Asia/Jakarta"
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		log.Fatalf("invalid APP_TIMEZONE %q: %v", zone, err)
	}
	time.Local = location

	// Connect to MongoDB
	client, err := database.Connect()
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Wire repositories into handlers
	courtRepo := infrastructure.NewMongoCourtRepository(client, database.DBName)
	bookingRepo := infrastructure.NewMongoBookingRepository(client, database.DBName)

	// Both steps are idempotent and run on every startup. Reconcile first so
	// minutes left behind by a failed cancel are freed before backfill runs.
	if freed, err := bookingRepo.ReconcileSlots(context.Background()); err != nil {
		log.Fatalf("Failed to reconcile booking slots: %v", err)
	} else if freed > 0 {
		log.Printf("reconciled booking slots: freed %d minutes held by inactive bookings", freed)
	}
	if conflicts, err := bookingRepo.BackfillSlots(context.Background()); err != nil {
		log.Fatalf("Failed to backfill booking slots: %v", err)
	} else if conflicts > 0 {
		log.Printf("warning: %d legacy bookings were skipped (overlap or malformed data); review them", conflicts)
	}
	userRepo := infrastructure.NewMongoUserRepository(client, database.DBName)
	refreshTokenRepo := infrastructure.NewMongoRefreshTokenRepository(client, database.DBName)
	revokedTokenRepo := infrastructure.NewMongoRevokedTokenRepository(client, database.DBName)

	// Back the admin role check with the injected user repository so
	// middleware never reaches for a global database handle.
	middleware.SetUserRoleLookup(userRepo)
	// Back the jti revocation check with the injected blacklist so
	// AuthMiddleware rejects tokens invalidated by logout.
	middleware.SetTokenBlacklist(revokedTokenRepo)

	deps := routes.Deps{
		Courts:   handlers.NewCourtHandler(courtRepo),
		Bookings: handlers.NewBookingHandler(bookingRepo, courtRepo),
		Auth:     handlers.NewAuthHandler(userRepo, refreshTokenRepo, revokedTokenRepo),
		Users:    handlers.NewUserHandler(userRepo),
	}

	// Setup router
	router := routes.SetupRouter(deps)

	log.Printf("Server starting on port %s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
