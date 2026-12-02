package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/golang-jwt/jwt/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/crypto/bcrypt"
)

var jwtKey []byte
var db *sql.DB

func init() {
	secret := os.Getenv("JWT_SECRET")

	if secret == "" {
		log.Fatal("JWT_SECRET is required")
	}

	jwtKey = []byte(secret)
}

type User struct {
	Username string `json:"username" binding:"required,max=50"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

// Database connection
func connectDB() {
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:3306)/%s?parseTime=true&timeout=5s&readTimeout=5s&writeTimeout=5s",
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_HOST"),
		os.Getenv("DB_NAME"),
	)

	var err error

	db, err = sql.Open("mysql", dsn)

	if err != nil {
		log.Fatal(err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			3*time.Second,
		)

		err = db.PingContext(ctx)
		cancel()

		if err == nil {
			log.Println("Connected to database")
			return
		}

		log.Println("Waiting for database...")
		time.Sleep(3 * time.Second)
	}

	log.Fatal("Could not connect to database")
}

// Initialize database
func createTable() {
	query := `
		CREATE TABLE IF NOT EXISTS users (
			id INT AUTO_INCREMENT PRIMARY KEY,
			username VARCHAR(50) UNIQUE NOT NULL,
			password VARCHAR(255) NOT NULL
		);
	`

	_, err := db.Exec(query)

	if err != nil {
		log.Fatal("Failed to create users table:", err)
	}
}

// Generate JWT
func generateToken(username string) (string, error) {
	claims := jwt.MapClaims{
		"username": username,
		"exp":      time.Now().Add(time.Hour * 24).Unix(),
		"iat":      time.Now().Unix(),
	}

	token := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		claims,
	)

	return token.SignedString(jwtKey)
}

func main() {
	connectDB()
	defer db.Close()

	createTable()

	// Initialize Gin router
	r := gin.New()

	// Middleware
	r.Use(gin.Logger())
	r.Use(prometheusMiddleware())
	r.Use(gin.Recovery())

	// Prometheus metrics endpoint
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	// Root endpoint
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "Auth Service Running",
			"service": "auth-service",
		})
	})

	// Kubernetes liveness probe
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "healthy",
		})
	})

	// Kubernetes readiness probe
	r.GET("/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(
			c.Request.Context(),
			2*time.Second,
		)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status": "not ready",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status": "ready",
		})
	})

	// Register endpoint
	r.POST("/register", func(c *gin.Context) {
		var user User

		if err := c.ShouldBindJSON(&user); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Invalid input",
			})
			return
		}

		hashed, err := bcrypt.GenerateFromPassword(
			[]byte(user.Password),
			bcrypt.DefaultCost,
		)

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Password hashing failed",
			})
			return
		}

		_, err = db.ExecContext(
			c.Request.Context(),
			"INSERT INTO users (username, password) VALUES (?, ?)",
			user.Username,
			string(hashed),
		)

		if err != nil {
			log.Println("Registration failed:", err)

			c.JSON(http.StatusBadRequest, gin.H{
				"error": "User already exists or database error",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"message": "User registered successfully",
		})
	})

	// Login endpoint
	r.POST("/login", func(c *gin.Context) {
		var user User

		if err := c.ShouldBindJSON(&user); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Invalid input",
			})
			return
		}

		var storedPassword string

		err := db.QueryRowContext(
			c.Request.Context(),
			"SELECT password FROM users WHERE username = ?",
			user.Username,
		).Scan(&storedPassword)

		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid credentials",
			})
			return
		}

		err = bcrypt.CompareHashAndPassword(
			[]byte(storedPassword),
			[]byte(user.Password),
		)

		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid credentials",
			})
			return
		}

		token, err := generateToken(user.Username)

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Token generation failed",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"token": token,
		})
	})

	log.Println("Auth Service running on port 8000")

	if err := r.Run(":8000"); err != nil {
		log.Fatal(err)
	}
}
