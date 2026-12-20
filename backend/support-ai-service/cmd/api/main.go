package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"tembus/support-ai-service/internal/handler"
	"tembus/support-ai-service/internal/provider"
	"tembus/support-ai-service/internal/repository"
	"tembus/support-ai-service/internal/triage"

	_ "github.com/lib/pq"
)

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Could not connect to database:", err)
	}
	defer func() {
		// Close pool tidak pernah menghentikan proses, tetapi galatnya dicatat:
		// penutupan yang gagal bisa berarti koneksi bocor.
		if closeErr := db.Close(); closeErr != nil {
			log.Printf("close database pool: %v", closeErr)
		}
	}()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(3)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.Ping(); err != nil {
		log.Fatal("Database is unreachable:", err)
	}

	svc := triage.New(triage.Config{
		Provider:                  provider.NewLocal(),
		Store:                     repository.NewPostgresStore(db),
		MinConfidence:             envFloat("SUPPORT_AI_MIN_CONFIDENCE"),
		MaxContextArticles:        envInt("SUPPORT_AI_MAX_CONTEXT_ARTICLES"),
		DailyCostQuotaMicros:      envInt64("SUPPORT_AI_DAILY_COST_QUOTA_MICROS"),
		PromptCostMicrosPer1K:     envInt64("SUPPORT_AI_PROMPT_COST_MICROS_PER_1K"),
		CompletionCostMicrosPer1K: envInt64("SUPPORT_AI_COMPLETION_COST_MICROS_PER_1K"),
	})
	h := handler.New(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/support/ai/messages", h.SendMessage)
	mux.HandleFunc("/api/v1/support/ai/conversations/{id}", h.GetConversation)
	mux.HandleFunc("/health", handler.Health)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8086"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("support-ai-service listening on :%s provider=%s", port, provider.NewLocal().Name())
	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Server failed to start:", err)
	}
}

func envInt(key string) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func envInt64(key string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(key)), 10, 64)
	if err != nil || value <= 0 {
		return 0
	}
	return value
}

func envFloat(key string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64)
	if err != nil || value <= 0 || value > 1 {
		return 0
	}
	return value
}
