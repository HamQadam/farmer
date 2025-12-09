// File: system/storage/providers/database/database.go
package database

import (
	"database/sql"
	"errors"
	"farmer/internal/logger"
	"farmer/system/storage"
	"fmt"
)

// SQLStore implements storage.DataStore for SQL databases.
// It expects a table structure: collection (TEXT), key_name (TEXT), value_data (BLOB/TEXT).
type SQLStore struct {
	db     *sql.DB
	driver string
}

// Initialize connects to the database and ensures the table exists.
// Properties expected: "driver" (e.g., sqlite3), "dsn" (connection string).
func (s *SQLStore) Initialize(properties map[string]interface{}) error {
	driver, ok := properties["driver"].(string)
	if !ok || driver == "" {
		return fmt.Errorf("SQLStore: 'driver' property is required")
	}
	dsn, ok := properties["dsn"].(string)
	if !ok || dsn == "" {
		return fmt.Errorf("SQLStore: 'dsn' property is required")
	}

	var err error
	s.db, err = sql.Open(driver, dsn)
	if err != nil {
		return fmt.Errorf("failed to open database connection: %w", err)
	}

	if err := s.db.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	s.driver = driver
	if err := s.ensureTable(); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	logger.Info("SQLStore initialized.", "driver", driver)
	return nil
}

func (s *SQLStore) Type() string { return "database" }

func (s *SQLStore) ensureTable() error {
	// Generic SQL creation. Syntax works for SQLite, Postgres, MySQL broadly.
	query := `
	CREATE TABLE IF NOT EXISTS farmer_data (
		collection VARCHAR(255),
		key_name VARCHAR(255),
		value_data TEXT,
		PRIMARY KEY (collection, key_name)
	);`
	_, err := s.db.Exec(query)
	return err
}

func (s *SQLStore) Get(collection string, key string) ([]byte, error) {
	var data []byte
	query := "SELECT value_data FROM farmer_data WHERE collection = ? AND key_name = ?"
	// Note: Placeholder syntax (?) depends on driver. Postgres uses $1.
	// For simplicity, assuming generic/SQLite compatible '?' here.
	if s.driver == "postgres" {
		query = "SELECT value_data FROM farmer_data WHERE collection = $1 AND key_name = $2"
	}

	err := s.db.QueryRow(query, collection, key).Scan(&data)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, storage.ErrKeyNotFound
		}
		return nil, err
	}
	return data, nil
}

func (s *SQLStore) Set(collection string, key string, value []byte) error {
	// Using generic UPSERT logic is tricky across DBs.
	// We will try simple DELETE then INSERT for maximum compatibility in this CLI.
	// Transaction is recommended.
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}

	delQuery := "DELETE FROM farmer_data WHERE collection = ? AND key_name = ?"
	insQuery := "INSERT INTO farmer_data (collection, key_name, value_data) VALUES (?, ?, ?)"
	if s.driver == "postgres" {
		delQuery = "DELETE FROM farmer_data WHERE collection = $1 AND key_name = $2"
		insQuery = "INSERT INTO farmer_data (collection, key_name, value_data) VALUES ($1, $2, $3)"
	}

	_, err = tx.Exec(delQuery, collection, key)
	if err != nil {
		tx.Rollback()
		return err
	}

	_, err = tx.Exec(insQuery, collection, key, value)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (s *SQLStore) Delete(collection string, key string) error {
	query := "DELETE FROM farmer_data WHERE collection = ? AND key_name = ?"
	if s.driver == "postgres" {
		query = "DELETE FROM farmer_data WHERE collection = $1 AND key_name = $2"
	}
	_, err := s.db.Exec(query, collection, key)
	return err
}

func (s *SQLStore) List(collection string, prefix string) ([]string, error) {
	query := "SELECT key_name FROM farmer_data WHERE collection = ? AND key_name LIKE ?"
	if s.driver == "postgres" {
		query = "SELECT key_name FROM farmer_data WHERE collection = $1 AND key_name LIKE $2"
	}

	rows, err := s.db.Query(query, collection, prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func (s *SQLStore) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}
