package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/yandrienko/webhook-delivery-service/internal/app"
)

func main() {
	if err := loadDotenv(); err != nil {
		log.Fatalf("load .env: %v", err)
	}

	config, err := app.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	application, err := app.New(config)
	if err != nil {
		log.Fatalf("initialize application: %v", err)
	}

	if err := application.Run(); err != nil {
		log.Fatalf("run application: %v", err)
	}
}

func loadDotenv() error {
	err := godotenv.Load(".env")
	if err == nil {
		return nil
	}
	if os.IsNotExist(err) {
		return nil
	}
	return fmt.Errorf("load .env: %w", err)
}
