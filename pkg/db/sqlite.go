package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
}

func Init(dataDir string) (*DB, error) {
	err := os.MkdirAll(dataDir, 0755)
	if err != nil {
		return nil, fmt.Errorf("failed to create data dir: %w", err)
	}

	dbPath := filepath.Join(dataDir, "db.sqlite")
	
	// Open DB
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// PRAGMAs for high performance
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}

	for _, p := range pragmas {
		_, err = db.Exec(p)
		if err != nil {
			return nil, fmt.Errorf("failed to execute pragma %s: %w", p, err)
		}
	}

	// Create tables
	schema := `
	CREATE TABLE IF NOT EXISTS packages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		sha256 TEXT NOT NULL UNIQUE,
		filename TEXT NOT NULL,
		size INTEGER NOT NULL,
		storage_path TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		last_accessed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		access_count INTEGER DEFAULT 1
	);

	CREATE TABLE IF NOT EXISTS repo_packages (
		arch TEXT NOT NULL,
		repo TEXT NOT NULL,
		package_id INTEGER NOT NULL,
		PRIMARY KEY (arch, repo, package_id),
		FOREIGN KEY (package_id) REFERENCES packages(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_repo_pkg ON repo_packages(arch, repo);
	CREATE INDEX IF NOT EXISTS idx_pkg_filename ON packages(filename);
	CREATE INDEX IF NOT EXISTS idx_lru ON packages(last_accessed_at);

	CREATE TABLE IF NOT EXISTS db_cache (
		arch TEXT NOT NULL,
		repo TEXT NOT NULL,
		filename TEXT NOT NULL,
		etag TEXT,
		last_modified TEXT,
		fetched_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (arch, repo, filename)
	);
	`

	_, err = db.Exec(schema)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return &DB{db}, nil
}

type PackageRecord struct {
	ID          int64
	SHA256      string
	Filename    string
	Size        int64
	StoragePath string
}

func (db *DB) FindPackage(arch, repo, filename string) (*PackageRecord, error) {
	query := `
		SELECT p.id, p.sha256, p.filename, p.size, p.storage_path 
		FROM packages p
		JOIN repo_packages rp ON p.id = rp.package_id
		WHERE rp.arch = ? AND rp.repo = ? AND p.filename = ?
	`
	row := db.QueryRow(query, arch, repo, filename)

	var p PackageRecord
	err := row.Scan(&p.ID, &p.SHA256, &p.Filename, &p.Size, &p.StoragePath)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // Cache miss
		}
		return nil, err
	}

	// Update last accessed in background
	go db.TouchPackage(p.ID)

	return &p, nil
}

func (db *DB) TouchPackage(id int64) {
	_, _ = db.Exec("UPDATE packages SET last_accessed_at = CURRENT_TIMESTAMP, access_count = access_count + 1 WHERE id = ?", id)
}

func (db *DB) FindPackageBySHA(sha256 string) (*PackageRecord, error) {
	query := `SELECT id, sha256, filename, size, storage_path FROM packages WHERE sha256 = ?`
	row := db.QueryRow(query, sha256)
	
	var p PackageRecord
	err := row.Scan(&p.ID, &p.SHA256, &p.Filename, &p.Size, &p.StoragePath)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (db *DB) AddPackageMapping(arch, repo string, packageID int64) error {
	_, err := db.Exec(`INSERT OR IGNORE INTO repo_packages (arch, repo, package_id) VALUES (?, ?, ?)`, arch, repo, packageID)
	return err
}

func (db *DB) InsertNewPackage(arch, repo string, p *PackageRecord) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Insert into packages
	res, err := tx.Exec(`
		INSERT INTO packages (sha256, filename, size, storage_path) 
		VALUES (?, ?, ?, ?)
	`, p.SHA256, p.Filename, p.Size, p.StoragePath)
	
	if err != nil {
		return fmt.Errorf("failed to insert package: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	p.ID = id

	// Insert mapping
	_, err = tx.Exec(`INSERT INTO repo_packages (arch, repo, package_id) VALUES (?, ?, ?)`, arch, repo, id)
	if err != nil {
		return fmt.Errorf("failed to insert repo mapping: %w", err)
	}

	return tx.Commit()
}
