package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Notification struct {
	Event  string `json:"event"`
	TaskID int    `json:"taskId"`
	Title  string `json:"title"`
	User   string `json:"user"`
}

// JSON response helper
func respondJSON(
	w http.ResponseWriter,
	status int,
	data interface{},
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// Root endpoint
func rootHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"message": "Notify Service Running",
		"service": "notify-service",
	})
}

// Kubernetes liveness probe
func healthHandler(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{
		"status": "healthy",
	})
}

// Kubernetes readiness probe
func readyHandler(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{
		"status": "ready",
	})
}

// Process notification
func notifyHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")

		respondJSON(w, http.StatusMethodNotAllowed,
			map[string]string{
				"error": "Method not allowed",
			})
		return
	}

	// Count incoming notification requests
	notificationsReceived.Inc()

	r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
	defer r.Body.Close()

	var notification Notification

	err := json.NewDecoder(r.Body).Decode(&notification)

	if err != nil {
		notificationsProcessed.WithLabelValues("failure").Inc()

		respondJSON(w, http.StatusBadRequest,
			map[string]string{
				"error": "Invalid notification payload",
			})
		return
	}

	if notification.Event == "" || notification.TaskID <= 0 {
		notificationsProcessed.WithLabelValues("failure").Inc()

		respondJSON(w, http.StatusBadRequest,
			map[string]string{
				"error": "Missing required notification fields",
			})
		return
	}

	// Simulate notification delivery
	logEntry, _ := json.Marshal(map[string]interface{}{
		"level":     "info",
		"event":     notification.Event,
		"taskId":    notification.TaskID,
		"timestamp": time.Now().UTC(),
	})

	log.Println(string(logEntry))

	// Record successful processing
	notificationsProcessed.WithLabelValues("success").Inc()

	respondJSON(w, http.StatusOK, map[string]string{
		"message": "Notification logged successfully",
		"status":  "success",
	})
}

func main() {
	port := os.Getenv("PORT")

	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/", rootHandler)
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/ready", readyHandler)
	mux.HandleFunc("/notify", notifyHandler)

	// Prometheus metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           prometheusMiddleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Start HTTP server
	go func() {
		log.Println("Notify Service running on port", port)

		if err := server.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	// Graceful shutdown
	stop := make(chan os.Signal, 1)

	signal.Notify(
		stop,
		syscall.SIGTERM,
		syscall.SIGINT,
	)

	<-stop

	log.Println("Shutdown signal received")

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)

	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatal("Shutdown failed:", err)
	}

	log.Println("Notify Service stopped successfully")
}
