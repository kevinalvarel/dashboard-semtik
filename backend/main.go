package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/resend/resend-go/v4"

	"semtik.id/backend/attendance"
	"semtik.id/backend/auth"
	"semtik.id/backend/config"
	"semtik.id/backend/database"
	"semtik.id/backend/email"
	"semtik.id/backend/middleware"
	"semtik.id/backend/model"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.AutoMigrate(&model.PesertaMahasiswa{}, &model.PesertaUMKM{}); err != nil {
		log.Printf("auto-migrate warning: %v", err)
	}

	handler := auth.NewHandler(db, auth.NewTokenManager(cfg.JWTSecret))
	emailHandler := email.NewHandler(
		db,
		resend.NewClient(cfg.ResendAPIKey),
		cfg.ResendFrom,
		cfg.WhatsAppGroupURL,
		cfg.EventName,
		cfg.GroupContact,
		cfg.YouTubeURL,
	)
	attendanceHandler := attendance.NewHandler(db)

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), middleware.CORS(cfg.FrontendURL))

	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "message": "SEMTIK API running"})
	})

	authRoutes := router.Group("/api/auth")
	{
		authRoutes.POST("/sign-up/email", handler.SignUp)
		authRoutes.POST("/sign-in/email", handler.SignIn)
		authRoutes.GET("/get-session", handler.GetSession)
		authRoutes.POST("/get-session", handler.GetSession)
		authRoutes.POST("/sign-out", handler.SignOut)
	}

	protected := router.Group("/api", handler.RequireAuth)
	{
		protected.GET("/overview", handler.Overview)
		protected.GET("/profile", handler.Profile)
		protected.GET("/attendance", attendanceHandler.List)
		protected.GET("/peserta", attendanceHandler.List)
		protected.GET("/peserta/mahasiswa", attendanceHandler.ListMahasiswa)
		protected.GET("/peserta/umkm", attendanceHandler.ListUMKM)
		protected.POST("/attendance/scan", attendanceHandler.Scan)
		protected.POST("/attendance/check-in", attendanceHandler.Scan)
		protected.POST("/emails/send", emailHandler.Send)
		protected.POST("/emails/send-all", emailHandler.SendAll)
		protected.POST("/emails/send-group", emailHandler.SendGroup)
		protected.POST("/emails/send-group-all", emailHandler.SendGroupAll)
	}

	log.Printf("SEMTIK API listening on :%s", cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
