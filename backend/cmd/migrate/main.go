package main

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/modeptrai/exam-model-backend/internal/config"
	"github.com/modeptrai/exam-model-backend/internal/migrations"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("Usage: go run ./cmd/migrate [up|down [steps]|status]")
	}

	if err := config.LoadConfig(); err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	db, err := gorm.Open(postgres.Open(config.Env.DBDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	cmd := os.Args[1]
	switch cmd {
	case "up":
		count, err := migrations.Up(db)
		if err != nil {
			log.Fatalf("Migration up failed: %v", err)
		}
		fmt.Printf("Applied %d migration(s)\n", count)
	case "down":
		steps := 1
		if len(os.Args) >= 3 {
			parsed, err := strconv.Atoi(os.Args[2])
			if err != nil || parsed <= 0 {
				log.Fatalf("Invalid steps value %q", os.Args[2])
			}
			steps = parsed
		}
		count, err := migrations.Down(db, steps)
		if err != nil {
			log.Fatalf("Migration down failed: %v", err)
		}
		fmt.Printf("Rolled back %d migration(s)\n", count)
	case "status":
		statuses, err := migrations.Status(db)
		if err != nil {
			log.Fatalf("Migration status failed: %v", err)
		}
		for _, st := range statuses {
			state := "PENDING"
			if st.Applied {
				state = fmt.Sprintf("APPLIED (%s)", st.AppliedAt.Format("2006-01-02 15:04:05"))
			}
			fmt.Printf("%06d_%s: %s\n", st.Version, st.Name, state)
		}
	default:
		log.Fatalf("Unknown command %q (expected: up, down, status)", cmd)
	}
}
