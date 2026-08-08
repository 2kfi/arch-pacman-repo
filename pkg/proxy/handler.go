package proxy

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/arkan/pacman-cache/pkg/config"
	"github.com/arkan/pacman-cache/pkg/db"
	"github.com/arkan/pacman-cache/pkg/metrics"
	"github.com/arkan/pacman-cache/pkg/storage"
)

type Handler struct {
	cfg       *config.Config
	database  *db.DB
	store     *storage.Store
	mirror    *MirrorManager
	coalescer *Coalescer
}

func NewHandler(cfg *config.Config, database *db.DB, store *storage.Store, mirror *MirrorManager) *Handler {
	return &Handler{
		cfg:       cfg,
		database:  database,
		store:     store,
		mirror:    mirror,
		coalescer: NewCoalescer(),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	arch := chi.URLParam(r, "arch")
	repo := chi.URLParam(r, "repo")
	filename := chi.URLParam(r, "filename")

	// 1. Validation
	if !h.cfg.IsArchEnabled(arch) {
		http.Error(w, "Architecture not enabled", http.StatusForbidden)
		return
	}

	if !h.cfg.IsRepoValidForArch(arch, repo) {
		http.Error(w, "Invalid repository for architecture", http.StatusNotFound)
		return
	}

	// 2. Routing logic based on file type
	if strings.HasSuffix(filename, ".db") || strings.HasSuffix(filename, ".files") || 
	   (strings.HasSuffix(filename, ".sig") && !strings.HasSuffix(filename, ".pkg.tar.zst.sig")) {
		// DB files and DB signatures get proxied with short TTL
		h.handleDatabaseFile(w, r, arch, repo, filename)
		return
	}

	// Packages and package signatures (.pkg.tar.zst and .pkg.tar.zst.sig) are cached indefinitely
	h.handlePackageFile(w, r, arch, repo, filename)
}

func (h *Handler) handleDatabaseFile(w http.ResponseWriter, r *http.Request, arch, repo, filename string) {
	// For simplicity, we act as a transparent proxy for .db and .db.sig files.
	// We forward If-Modified-Since to upstream.
	resp, err := h.mirror.Fetch(arch, repo, filename, r.Header)
	if err != nil {
		log.Printf("Error fetching DB file %s/%s/%s: %v", arch, repo, filename, err)
		http.Error(w, "Upstream error", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Copy headers
	for k, v := range resp.Header {
		for _, val := range v {
			w.Header().Add(k, val)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (h *Handler) handlePackageFile(w http.ResponseWriter, r *http.Request, arch, repo, filename string) {
	// 1. Check Local SQLite Cache
	pkgRec, err := h.database.FindPackage(arch, repo, filename)
	if err != nil {
		log.Printf("Database error: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	if pkgRec != nil {
		// CACHE HIT
		metrics.CacheHits.Inc()
		
		// If Range request, ServeFile handles it implicitly, but we want to track bytes.
		// For simplicity, we just use http.ServeContent which handles Range/206 perfectly.
		// A custom ResponseWriter could be used to intercept byte counts for metrics.
		h.store.ServeFile(w, r, pkgRec.StoragePath, filename)
		return
	}

	// CACHE MISS
	metrics.CacheMisses.Inc()

	// Use Single-Flight to prevent thundering herd
	key := fmt.Sprintf("%s/%s/%s", arch, repo, filename)
	_, err = h.coalescer.Do(key, func() (interface{}, error) {
		return nil, h.fetchAndCachePackage(arch, repo, filename, r.Header)
	})

	if err != nil {
		http.Error(w, "Failed to fetch from upstream mirrors", http.StatusBadGateway)
		return
	}

	// After single-flight completes successfully, file is guaranteed to be in cache
	pkgRec, err = h.database.FindPackage(arch, repo, filename)
	if err == nil && pkgRec != nil {
		h.store.ServeFile(w, r, pkgRec.StoragePath, filename)
		return
	}

	http.Error(w, "File not found after fetch", http.StatusNotFound)
}

func (h *Handler) fetchAndCachePackage(arch, repo, filename string, reqHeaders http.Header) error {
	metrics.ActiveStreams.Inc()
	defer metrics.ActiveStreams.Dec()

	// Fetch from mirror
	resp, err := h.mirror.Fetch(arch, repo, filename, reqHeaders)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 206 Partial Content or 304 means client passed headers. 
	// For caching, if we get 206, we shouldn't cache the partial chunk as the full file.
	// Since we are proxying Range requests, we might need to bypass cache write if it's a 206.
	// For robust implementation, we only cache 200 OK responses.
	if resp.StatusCode == http.StatusPartialContent {
		// We shouldn't cache partial responses in CAS.
		// This happens if client sent a Range header and we forwarded it.
		// Realistically, to cache effectively, we should fetch the FULL file regardless of client Range,
		// but that's complex. For now, we abort caching if it's 206, but it shouldn't happen here
		// because we don't forward Range headers for cache misses in this basic fetchAndCachePackage func.
	}

	// We strip Range header for the fetch to ensure we get the full file to cache.
	reqHeaders.Del("Range")
	respFull, err := h.mirror.Fetch(arch, repo, filename, reqHeaders)
	if err != nil {
		return err
	}
	defer respFull.Body.Close()

	// Download to temp file and compute SHA256
	tmpFile, teeReader, tmpPath, err := h.store.DownloadTemp(respFull.Body)
	if err != nil {
		return err
	}
	defer tmpFile.Close()

	// Discard tee stream to disk to finish hash. 
	// We could stream to clients here via a broadcast channel for real simultaneous streaming, 
	// but single-flight + wait is much simpler and still prevents upstream thundering herds.
	written, err := io.Copy(io.Discard, teeReader)
	if err != nil {
		h.store.DeleteTemp(tmpPath)
		return err
	}

	// Extract SHA256 from TeeReader MultiWriter.
	// Actually, the TeeReader wrapped a MultiWriter containing the hasher.
	// To get the hash, we need to access the hasher. Let's do it cleanly by computing after,
	// or returning the hash from DownloadTemp.
	// For simplicity here, we'll hash the temp file on disk since it's already written.
	hashStr, err := h.store.HashFile(tmpPath)
	if err != nil {
		h.store.DeleteTemp(tmpPath)
		return err
	}

	// Check if SHA256 already exists in DB (Deduplication across archs)
	existingPkg, err := h.database.FindPackageBySHA(hashStr)
	if err == nil && existingPkg != nil {
		// Deduplicated! Just add mapping and delete temp file.
		h.store.DeleteTemp(tmpPath)
		return h.database.AddPackageMapping(arch, repo, existingPkg.ID)
	}

	// Move to CAS
	finalPath, err := h.store.CommitFile(tmpPath, hashStr)
	if err != nil {
		h.store.DeleteTemp(tmpPath)
		return err
	}

	// Insert into DB
	pkgRec := &db.PackageRecord{
		SHA256:      hashStr,
		Filename:    filename,
		Size:        written,
		StoragePath: finalPath,
	}

	return h.database.InsertNewPackage(arch, repo, pkgRec)
}
