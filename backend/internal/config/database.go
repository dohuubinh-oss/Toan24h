package config

import (
	"fmt"
	"log"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"github.com/modeptrai/exam-model-backend/internal/migrations"
	"github.com/modeptrai/exam-model-backend/internal/models"
)

var DB *gorm.DB

// CoreModels returns all core relational models managed by GORM AutoMigrate.
func CoreModels() []interface{} {
	return []interface{}{
		&models.User{},
		&models.Lecture{},
		&models.Question{},
		&models.Exam{},
		&models.Submission{},
		&models.LectureBookmark{},
		&models.Notification{},
		&models.AuditLog{},
		&models.Transaction{},
		&models.XPTransaction{},
		&models.Voucher{},
		&models.VoucherUsage{},
	}
}

// MigrateDB runs idempotent schema migrations, vector extension setup, and foreign key guards.
func MigrateDB(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}

	// Safe column migration: rename quick_solve_tips to short_answer if table exists
	if db.Migrator().HasTable(&models.Question{}) {
		hasOld := db.Migrator().HasColumn(&models.Question{}, "quick_solve_tips")
		hasNew := db.Migrator().HasColumn(&models.Question{}, "short_answer")
		if hasOld && !hasNew {
			_ = db.Migrator().RenameColumn(&models.Question{}, "quick_solve_tips", "short_answer")
		} else if hasOld && hasNew {
			_ = db.Exec("UPDATE questions SET short_answer = quick_solve_tips WHERE (short_answer IS NULL OR short_answer = '') AND quick_solve_tips IS NOT NULL AND quick_solve_tips != ''")
		}
	}

	if err := db.AutoMigrate(CoreModels()...); err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}

	// Enable pgvector extension and migrate FAQDocument if pgvector is available
	if extErr := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; extErr == nil {
		if faqErr := db.AutoMigrate(&models.FAQDocument{}); faqErr != nil {
			log.Printf("Warning: failed to migrate FAQDocument: %v", faqErr)
		} else if idxErr := db.Exec("CREATE INDEX IF NOT EXISTS idx_faq_documents_embedding_hnsw ON faq_documents USING hnsw (embedding vector_cosine_ops)").Error; idxErr != nil {
			log.Printf("Warning: failed to create HNSW index on faq_documents.embedding: %v", idxErr)
		}
	} else {
		log.Printf("Notice: vector extension not enabled or not supported in current postgres instance: %v", extErr)
	}

	// Đảm bảo ràng buộc khoá ngoại câu hỏi con tự động CASCADE khi xoá câu hỏi cha
	if db.Dialector != nil && db.Dialector.Name() == "postgres" {
		if err := db.Exec(`
			DO $$ 
			BEGIN 
				IF EXISTS (
					SELECT 1 FROM pg_constraint c 
					WHERE c.conname = 'fk_questions_sub_questions' 
					AND c.confdeltype != 'c'
				) THEN
					ALTER TABLE questions DROP CONSTRAINT fk_questions_sub_questions;
					ALTER TABLE questions ADD CONSTRAINT fk_questions_sub_questions 
						FOREIGN KEY (parent_id) REFERENCES questions(id) ON DELETE CASCADE;
				END IF;
			END $$;
		`).Error; err != nil {
			log.Printf("Warning: failed to ensure fk_questions_sub_questions cascade: %v", err)
		}
	}

	// Run versioned SQL migrations on Postgres connections
	if db.Dialector != nil && db.Dialector.Name() == "postgres" {
		if _, err := migrations.Up(db); err != nil {
			return fmt.Errorf("failed to run versioned migrations: %w", err)
		}
	}

	return nil
}

// ConnectDB initializes the PostgreSQL connection via GORM.
func ConnectDB(dsn string) error {
	var err error
	DB, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
		PrepareStmt: true,
	})
	if err != nil {
		return fmt.Errorf("failed to connect database: %w", err)
	}

	if err := MigrateDB(DB); err != nil {
		return err
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return fmt.Errorf("failed to get sql.DB from gorm.DB: %w", err)
	}

	// Optimize connection pool for high concurrency
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetMaxIdleConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(10 * time.Minute)

	log.Println("Successfully connected to PostgreSQL database")
	return nil
}
