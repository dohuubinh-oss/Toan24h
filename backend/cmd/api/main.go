package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/handlers"
	"github.com/modeptrai/exam-model-backend/internal/routes"
	"github.com/modeptrai/exam-model-backend/internal/services"
	"github.com/modeptrai/exam-model-backend/internal/utils"
)

func main() {
	log.Println("Starting Toan24h API Server...")

	// 1. Load config
	if err := config.LoadConfig(); err != nil {
		log.Fatalf("Config error: %v", err)
	}
	utils.InitGlobalGeminiPool()

	// Đồng bộ chế độ Gin từ file .env / environment (debug / release / test)
	if ginMode := os.Getenv("GIN_MODE"); ginMode != "" {
		gin.SetMode(ginMode)
	}

	// 1b. Khởi tạo Sentry (chỉ hoạt động khi có SENTRY_DSN)
	flushSentry := utils.InitSentry(config.Env.SentryDSN, gin.Mode())
	defer flushSentry()

	// 2. Connect Database & Run Unified Auto Migration (Fail Fast if error)
	if err := config.ConnectDB(config.Env.DBDSN); err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}

	// 3. Connect Redis (Fail Fast if error)
	if err := config.ConnectRedis(config.Env.RedisURL); err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var workersWG sync.WaitGroup

	// 4. Start Background Cronjobs & Workers (chỉ chạy sau khi DB & Redis đã kết nối thành công)
	services.StartCronJobs(rootCtx, &workersWG, config.DB)
	services.StartVoucherCleanupWorker(rootCtx, &workersWG, config.DB, 30*24*time.Hour)
	services.StartGradingWorkers(rootCtx, &workersWG, 5, handlers.ProcessExamGrading)
	services.StartCheatEventWorkers(rootCtx, &workersWG, config.DB, 2*time.Second, 100)
	services.StartTelegramBotPoller(rootCtx, &workersWG, config.DB)

	workersWG.Add(1)
	go func() {
		defer workersWG.Done()
		faqRag := services.NewFAQRagService(config.DB)
		bgCtx, cancel := context.WithTimeout(rootCtx, 2*time.Minute)
		defer cancel()
		if _, err := faqRag.BackfillMissingFAQEmbeddings(bgCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("[FAQ RAG] Background backfill warning: %v", err)
		}
	}()

	// 5. Khởi động Web Server (Gin) với Graceful Shutdown
	r := routes.SetupRouter()
	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		log.Println("Server running on port 8080...")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	<-rootCtx.Done()
	log.Println("Shutdown signal received, draining HTTP server and background workers...")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server forced shutdown: %v", err)
	}

	workersDone := make(chan struct{})
	go func() {
		workersWG.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
		log.Println("All background workers stopped cleanly.")
	case <-time.After(15 * time.Second):
		log.Println("Timed out waiting for background workers to stop.")
	}

	log.Println("Toan24h API Server exited.")
}
