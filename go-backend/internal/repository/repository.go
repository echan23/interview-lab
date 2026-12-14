// Package repository is the room content store, backed by SQLite.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var DB *sql.DB

const defaultPath = "./data/interviewlab.db"

const schema = `CREATE TABLE IF NOT EXISTS codefiles (
	roomID      TEXT PRIMARY KEY,
	content     TEXT NOT NULL,
	last_edited TIMESTAMP NOT NULL
);`

func Init() {
	path := os.Getenv("SQLITE_PATH")
	if path == "" {
		path = defaultPath
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatalf("SQLite directory could not be created: %v", err)
	}

	// WAL lets reads run alongside the periodic room writes; busy_timeout makes
	// a writer wait instead of failing when another write holds the lock.
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		log.Fatalf("SQLite open failed: %v", err)
	}
	// SQLite allows one writer at a time; a single connection avoids lock contention
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("SQLite schema setup failed: %v", err)
	}
	log.Println("Connected to SQLite at", path)
	DB = db
}

var ErrRoomNotFound = errors.New("Room not found in database")

func SaveToDB(ctx context.Context, roomID string, content string, editTime time.Time) error {
	query := `INSERT INTO codefiles(roomID, content, last_edited)
				VALUES(?, ?, ?)
				ON CONFLICT (roomID) DO UPDATE
				SET content = excluded.content,
					last_edited = excluded.last_edited;`
	_, err := DB.ExecContext(ctx, query, roomID, content, editTime.UTC())
	return err
}

func RetrieveContent(ctx context.Context, roomID string) (string, error) {
	query := `SELECT content FROM codefiles WHERE roomID = ?`

	var content string
	err := DB.QueryRowContext(ctx, query, roomID).Scan(&content)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrRoomNotFound
		}
		return "", fmt.Errorf("Failed to retrieve content from SQLite %s: %w", roomID, err)
	}
	return content, nil
}
