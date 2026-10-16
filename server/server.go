package main

// @title           Chen API
// @version         1.0
// @description     API documentation for the Chen, a music compatibility and social platform.
// @host            localhost:8080
// @BasePath        /api/v1
//server file for chen proprietary backend
import (
	_ "chen/docs"
	"chen/internal/activity"
	"chen/internal/admin"
	"chen/internal/auth"
	"chen/internal/chen"
	"chen/internal/compatibility"
	"chen/internal/friends"
	"chen/internal/messages"
	"chen/internal/notifications"
	"chen/internal/profile"
	"chen/internal/reactions"
	"chen/internal/referrals"
	"chen/internal/spotify"
	"chen/pkg/supabase"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func main() {

	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	if err := supabase.InitClient(); err != nil {
		log.Printf("Warning: Failed to initialize Supabase client: %v", err)
	} else {
		log.Println("Supabase client initialized successfully")
	}

	// concurrency!!!!!
	go spotify.StartPoller()
	if os.Getenv("ENABLE_LISTENING_NOTIFICATIONS_SCHEDULER") == "true" {
		go notifications.StartListeningInsightsScheduler()
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "5001"
	}

	router := gin.Default()
	// The mobile app doesn't need CORS; only browser origins listed in
	// CORS_ALLOWED_ORIGINS (comma-separated, e.g. for Expo web) are allowed.
	allowedOrigins := map[string]bool{}
	for _, origin := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowedOrigins[origin] = true
		}
	}
	router.Use(func(c *gin.Context) {
		if origin := c.GetHeader("Origin"); allowedOrigins[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"message": "Chen is alive",
		})
	})


	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	router.GET("/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	v1 := router.Group("/api/v1")
	{
	
		auth.RegisterPublicRoutes(v1.Group("/auth"))

		protected := v1.Group("")
		protected.Use(auth.JWTMiddleware())
		{

			auth.RegisterProtectedRoutes(protected.Group("/auth"))

			spotify.RegisterRoutes(protected.Group("/spotify"))
			friends.RegisterRoutes(protected.Group("/friends"))
			activity.RegisterRoutes(protected.Group("/activity"))
			profile.RegisterProfileRoutes(protected.Group("/profile"))
			compatibility.RegisterRoutes(protected.Group("/compatibility"))
			chen.RegisterRoutes(protected.Group("/chen"))
			referrals.RegisterRoutes(protected.Group("/referrals"))
			notifications.RegisterRoutes(protected.Group("/notifications"))
			messages.RegisterRoutes(protected.Group("/messages"))
			reactions.RegisterRoutes(protected.Group("/reactions"))
		}
	}
	adminGroup := router.Group("/admin")
	adminGroup.Use(admin.AdminMiddleware())
	admin.RegisterRoutes(adminGroup)

	log.Printf("Server starting on port %s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
