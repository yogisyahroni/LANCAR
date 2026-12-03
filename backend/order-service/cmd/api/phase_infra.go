package main

import (
	"database/sql"
	"log"
	"os"

	"tembus/order-service/internal/middleware"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	_ "tembus/order-service/internal/handler/docs"
)

// phaseInfra mirrors the matching span of the original straight-line main.
func (a *app) phaseInfra() {
	// Database connections
	a.dbConn = os.Getenv("DATABASE_URL")
	a.readDbConn = os.Getenv("READ_DATABASE_URL")
	if a.readDbConn == "" {
		a.readDbConn = a.dbConn // Fallback to primary if replica is not defined
	}

	a.db, a.err = sql.Open("postgres", a.dbConn)
	if a.err != nil {
		log.Fatal("Failed to connect to primary database:", a.err)
	}
	a.closers = append(a.closers, func() { a.db.Close() })
	applyPoolLimits(a.db, "PG_POOL_MAX", 25)
	middleware.SetDB(a.db)

	a.readDB, a.err = sql.Open("postgres", a.readDbConn)
	if a.err != nil {
		log.Fatal("Failed to connect to read database:", a.err)
	}
	a.closers = append(a.closers, func() { a.readDB.Close() })
	applyPoolLimits(a.readDB, "PG_READ_POOL_MAX", 25)
	a.writeDB = sqlx.NewDb(a.db, "postgres")

	// Redis connection
	a.redisURL = os.Getenv("REDIS_URL")
	if a.redisURL == "" {
		if isProductionRuntime() {
			log.Fatal("REDIS_URL is required in production")
		}
		a.redisURL = "redis://localhost:6379"
	}
	a.redisOpts, a.err = redis.ParseURL(a.redisURL)
	if a.err != nil {
		log.Fatalf("Failed to parse Redis URL: %v", a.err)
	}
	a.rdb = redis.NewClient(a.redisOpts)
	a.closers = append(a.closers, func() { a.rdb.Close() })

	// Maps API Key
	a.mapsKey = os.Getenv("TOMTOM_SERVER_API_KEY")
	if a.mapsKey == "" {
		a.mapsKey = os.Getenv("TOMTOM_API_KEY")
	}

}
