package main

import (
	"context"
	"log"
	"os"

	"chen/migrations"
	"github.com/joho/godotenv"
	interlude "github.com/quinnn-labs/interlude-go"
)

func main() {
	_ = godotenv.Load("../.env", ".env")
	projectID := os.Getenv("INTERLUDE_PROJECT_ID")
	publishableKey := os.Getenv("INTERLUDE_PUBLISHABLE_KEY")
	secretKey := os.Getenv("INTERLUDE_SECRET_KEY")
	if projectID == "" || publishableKey == "" || secretKey == "" {
		log.Fatal("INTERLUDE_PROJECT_ID, INTERLUDE_PUBLISHABLE_KEY, and INTERLUDE_SECRET_KEY must be set")
	}

	client := interlude.NewClient(
		interlude.WithProjectID(projectID),
		interlude.WithPublishableKey(publishableKey),
		interlude.WithAPIKey(secretKey),
	)
	if err := migrations.ApplyInterlude(context.Background(), client); err != nil {
		log.Fatal(err)
	}
	log.Println("Interlude backend migrations complete")
}
