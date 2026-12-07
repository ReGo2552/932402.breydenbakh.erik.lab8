package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lab8-catalog/internal/db"
	"lab8-catalog/internal/handler"
)

const (
	defaultPort      = "8080"
	defaultDBPath    = "catalog.db"
	defaultStaticDir = "web"

	envPort   = "PORT"
	envDBPath = "DB_PATH"
)

func main() {
	port := envOrDefault(envPort, defaultPort)
	dbPath := envOrDefault(envDBPath, defaultDBPath)

	conn, err := db.Open(dbPath, true)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer conn.Close()

	mux := http.NewServeMux()
	h := handler.New(db.NewStore(conn))
	h.RegisterRoutes(mux, defaultStaticDir)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("catalog server listening on http://localhost:%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
