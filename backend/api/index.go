package handler

import (
	"log"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"

	"semtik.id/backend/server"
)

var (
	once    sync.Once
	router  *gin.Engine
	initErr error
)

func getRouter() (*gin.Engine, error) {
	once.Do(func() {
		router, _, initErr = server.NewRouter()
		if initErr != nil {
			log.Printf("router init error: %v", initErr)
		}
	})
	return router, initErr
}

// Handler is the Vercel serverless entrypoint for all HTTP requests.
func Handler(w http.ResponseWriter, r *http.Request) {
	engine, err := getRouter()
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	engine.ServeHTTP(w, r)
}

