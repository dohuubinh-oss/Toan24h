package migrations

import (
	"fmt"
	"io/fs"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	embeddedmigrations "github.com/modeptrai/exam-model-backend/migrations"
	"gorm.io/gorm"
)

// Migration represents a single versioned up/down SQL migration pair.
type Migration struct {
	Version int64
	Name    string
	UpSQL   string
	DownSQL string
}

// MigrationStatus represents the applied state of a migration version.
type MigrationStatus struct {
	Version   int64
	Name      string
	Applied   bool
	AppliedAt *time.Time
}

type schemaMigration struct {
	Version   int64     `gorm:"primaryKey"`
	Name      string    `gorm:"type:text;not null"`
	AppliedAt time.Time `gorm:"not null;default:now()"`
}

func (schemaMigration) TableName() string {
	return "schema_migrations"
}

// LoadMigrations reads and pairs all embedded *.up.sql and *.down.sql files sorted by version.
func LoadMigrations() ([]Migration, error) {
	return LoadMigrationsFromFS(embeddedmigrations.FS)
}

// LoadMigrationsFromFS reads and pairs *.up.sql and *.down.sql files from any fs.FS.
func LoadMigrationsFromFS(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	byVersion := make(map[int64]*Migration)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fileName := entry.Name()
		if !strings.HasSuffix(fileName, ".sql") {
			continue
		}

		var direction, base string
		switch {
		case strings.HasSuffix(fileName, ".up.sql"):
			direction = "up"
			base = strings.TrimSuffix(fileName, ".up.sql")
		case strings.HasSuffix(fileName, ".down.sql"):
			direction = "down"
			base = strings.TrimSuffix(fileName, ".down.sql")
		default:
			continue
		}

		parts := strings.SplitN(base, "_", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid migration filename %q: expected <version>_<name>.(up|down).sql", fileName)
		}

		version, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q: %w", fileName, err)
		}

		contentBytes, err := fs.ReadFile(fsys, fileName)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", fileName, err)
		}

		m, ok := byVersion[version]
		if !ok {
			m = &Migration{Version: version, Name: parts[1]}
			byVersion[version] = m
		} else if m.Name != parts[1] {
			return nil, fmt.Errorf("mismatched migration name for version %d: %q vs %q", version, m.Name, parts[1])
		}

		if direction == "up" {
			m.UpSQL = string(contentBytes)
		} else {
			m.DownSQL = string(contentBytes)
		}
	}

	list := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if strings.TrimSpace(m.UpSQL) == "" {
			return nil, fmt.Errorf("migration %d (%s) is missing .up.sql", m.Version, m.Name)
		}
		if strings.TrimSpace(m.DownSQL) == "" {
			return nil, fmt.Errorf("migration %d (%s) is missing .down.sql", m.Version, m.Name)
		}
		list = append(list, *m)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Version < list[j].Version
	})
	return list, nil
}

func ensureTrackingTable(db *gorm.DB) error {
	return db.AutoMigrate(&schemaMigration{})
}

func execSQLStatements(tx *gorm.DB, sql string) error {
	for _, stmt := range SplitSQLStatements(sql) {
		if err := tx.Session(&gorm.Session{PrepareStmt: false}).Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

// SplitSQLStatements splits a SQL script into individual statements while respecting
// single-line comments (--), single-quoted strings ('...'), and $$ dollar-quoted blocks.
func SplitSQLStatements(sql string) []string {
	var statements []string
	var buf strings.Builder
	inSingleQuote := false
	inDollarQuote := false
	inLineComment := false

	for i := 0; i < len(sql); i++ {
		ch := sql[i]

		if inLineComment {
			buf.WriteByte(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}

		if !inSingleQuote && !inDollarQuote && ch == '-' && i+1 < len(sql) && sql[i+1] == '-' {
			inLineComment = true
			buf.WriteByte(ch)
			buf.WriteByte(sql[i+1])
			i++
			continue
		}

		if !inSingleQuote && ch == '$' && i+1 < len(sql) && sql[i+1] == '$' {
			inDollarQuote = !inDollarQuote
			buf.WriteByte(ch)
			buf.WriteByte(sql[i+1])
			i++
			continue
		}

		if !inDollarQuote && ch == '\'' {
			buf.WriteByte(ch)
			if inSingleQuote && i+1 < len(sql) && sql[i+1] == '\'' {
				// Escaped single quote ('')
				buf.WriteByte(sql[i+1])
				i++
			} else {
				inSingleQuote = !inSingleQuote
			}
			continue
		}

		if !inSingleQuote && !inDollarQuote && ch == ';' {
			if stmt := strings.TrimSpace(buf.String()); stmt != "" {
				statements = append(statements, stmt)
			}
			buf.Reset()
			continue
		}

		buf.WriteByte(ch)
	}

	if stmt := strings.TrimSpace(buf.String()); stmt != "" {
		statements = append(statements, stmt)
	}
	return statements
}

// Up applies all pending versioned migrations in ascending order.
func Up(db *gorm.DB) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("database handle is nil")
	}
	if err := ensureTrackingTable(db); err != nil {
		return 0, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	all, err := LoadMigrations()
	if err != nil {
		return 0, err
	}

	var applied []schemaMigration
	if err := db.Find(&applied).Error; err != nil {
		return 0, fmt.Errorf("query applied migrations: %w", err)
	}
	appliedSet := make(map[int64]bool, len(applied))
	for _, row := range applied {
		appliedSet[row.Version] = true
	}

	appliedCount := 0
	for _, m := range all {
		if appliedSet[m.Version] {
			continue
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := execSQLStatements(tx, m.UpSQL); err != nil {
				return fmt.Errorf("execute migration %06d_%s up: %w", m.Version, m.Name, err)
			}
			record := schemaMigration{
				Version:   m.Version,
				Name:      m.Name,
				AppliedAt: time.Now().UTC(),
			}
			if err := tx.Create(&record).Error; err != nil {
				return fmt.Errorf("record migration %06d_%s: %w", m.Version, m.Name, err)
			}
			return nil
		})
		if err != nil {
			return appliedCount, err
		}
		log.Printf("[MIGRATE UP] Applied %06d_%s", m.Version, m.Name)
		appliedCount++
	}

	return appliedCount, nil
}

// Down rolls back the latest `steps` applied migrations (or 1 if steps <= 0).
func Down(db *gorm.DB, steps int) (int, error) {
	if db == nil {
		return 0, fmt.Errorf("database handle is nil")
	}
	if steps <= 0 {
		steps = 1
	}
	if err := ensureTrackingTable(db); err != nil {
		return 0, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	all, err := LoadMigrations()
	if err != nil {
		return 0, err
	}
	byVersion := make(map[int64]Migration, len(all))
	for _, m := range all {
		byVersion[m.Version] = m
	}

	var applied []schemaMigration
	if err := db.Order("version desc").Limit(steps).Find(&applied).Error; err != nil {
		return 0, fmt.Errorf("query applied migrations: %w", err)
	}

	rolledBack := 0
	for _, row := range applied {
		m, ok := byVersion[row.Version]
		if !ok {
			return rolledBack, fmt.Errorf("cannot rollback unknown migration version %d (%s)", row.Version, row.Name)
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := execSQLStatements(tx, m.DownSQL); err != nil {
				return fmt.Errorf("execute migration %06d_%s down: %w", m.Version, m.Name, err)
			}
			if err := tx.Where("version = ?", m.Version).Delete(&schemaMigration{}).Error; err != nil {
				return fmt.Errorf("remove migration record %06d_%s: %w", m.Version, m.Name, err)
			}
			return nil
		})
		if err != nil {
			return rolledBack, err
		}
		log.Printf("[MIGRATE DOWN] Rolled back %06d_%s", m.Version, m.Name)
		rolledBack++
	}

	return rolledBack, nil
}

// Status returns all known migrations along with their applied status.
func Status(db *gorm.DB) ([]MigrationStatus, error) {
	if db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	if err := ensureTrackingTable(db); err != nil {
		return nil, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	all, err := LoadMigrations()
	if err != nil {
		return nil, err
	}

	var applied []schemaMigration
	if err := db.Find(&applied).Error; err != nil {
		return nil, fmt.Errorf("query applied migrations: %w", err)
	}
	appliedMap := make(map[int64]schemaMigration, len(applied))
	for _, row := range applied {
		appliedMap[row.Version] = row
	}

	statuses := make([]MigrationStatus, 0, len(all))
	for _, m := range all {
		st := MigrationStatus{
			Version: m.Version,
			Name:    m.Name,
		}
		if row, ok := appliedMap[m.Version]; ok {
			t := row.AppliedAt
			st.Applied = true
			st.AppliedAt = &t
		}
		statuses = append(statuses, st)
	}
	return statuses, nil
}
