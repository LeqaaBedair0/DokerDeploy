package main

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"method", "route", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route"},
	)

	httpRequestsInFlight = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "Number of HTTP requests currently being processed.",
		},
	)

	authenticationAttempts = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "authentication_attempts_total",
			Help: "Total authentication attempts by operation and outcome.",
		},
		[]string{"operation", "outcome"},
	)
)

func prometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		// Exclude metrics scraping and Kubernetes probes.
		switch c.Request.URL.Path {
		case "/metrics", "/health", "/ready":
			c.Next()
			return
		}

		start := time.Now()

		httpRequestsInFlight.Inc()
		defer httpRequestsInFlight.Dec()

		c.Next()

		duration := time.Since(start).Seconds()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}

		method := c.Request.Method
		status := c.Writer.Status()

		httpRequestsTotal.WithLabelValues(
			method,
			route,
			strconv.Itoa(status),
		).Inc()

		httpRequestDuration.WithLabelValues(
			method,
			route,
		).Observe(duration)

		if method == "POST" &&
			(route == "/login" || route == "/register") {

			outcome := "failure"

			if status >= 200 && status < 300 {
				outcome = "success"
			} else if status >= 500 {
				outcome = "error"
			}

			authenticationAttempts.WithLabelValues(
				route[1:],
				outcome,
			).Inc()
		}
	}
}
