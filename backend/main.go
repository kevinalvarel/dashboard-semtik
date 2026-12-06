package main

import (
	"log"

	"semtik.id/backend/server"
)

func main() {
	router, port, err := server.NewRouter()
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("SEMTIK API listening on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
