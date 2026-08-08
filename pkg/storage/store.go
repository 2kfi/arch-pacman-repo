package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

type Store struct {
	BaseDir string
}

func NewStore(dataDir string) *Store {
	baseDir := filepath.Join(dataDir, "store")
	os.MkdirAll(baseDir, 0755)
	return &Store{BaseDir: baseDir}
}

// ServeFile handles 206 Partial Content automatically via http.ServeContent
func (s *Store) ServeFile(w http.ResponseWriter, r *http.Request, pkgPath string, filename string) {
	fullPath := filepath.Join(s.BaseDir, pkgPath)
	file, err := os.Open(fullPath)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	http.ServeContent(w, r, filename, stat.ModTime(), file)
}

// DownloadTemp creates a temp file and a TeeReader to compute SHA256 while streaming
func (s *Store) DownloadTemp(upstream io.Reader) (*os.File, io.Reader, string, error) {
	tempPath := filepath.Join(s.BaseDir, "tmp")
	os.MkdirAll(tempPath, 0755)

	uuidVal := uuid.New().String()
	tmpFile := filepath.Join(tempPath, uuidVal+".tmp")

	file, err := os.Create(tmpFile)
	if err != nil {
		return nil, nil, "", err
	}

	hasher := sha256.New()
	multiWriter := io.MultiWriter(file, hasher)

	// We return a TeeReader so the proxy can stream to the client while writing to disk & hashing
	tee := io.TeeReader(upstream, multiWriter)

	return file, tee, tmpFile, nil
}

// CommitFile atomically moves the temporary file to its final CAS destination
func (s *Store) CommitFile(tmpFile string, sha256hash string) (string, error) {
	// e.g. store/5f/5f8a9b2c3d4e...
	prefix := sha256hash[:2]
	destDir := filepath.Join(s.BaseDir, prefix)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", err
	}

	destPath := filepath.Join(destDir, sha256hash)
	
	// Atomic rename
	err := os.Rename(tmpFile, destPath)
	if err != nil {
		return "", err
	}

	// Return relative path
	return filepath.Join(prefix, sha256hash), nil
}

func (s *Store) DeleteTemp(tmpFile string) {
	os.Remove(tmpFile)
}

// HashFile hashes a file that is already on disk (e.g. custom packages)
func (s *Store) HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
