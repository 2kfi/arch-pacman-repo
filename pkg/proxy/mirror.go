package proxy

import (
	"fmt"
	"net/http"
	"time"

	"github.com/arkan/pacman-cache/pkg/config"
)

type MirrorManager struct {
	cfg    *config.Config
	client *http.Client
}

func NewMirrorManager(cfg *config.Config) *MirrorManager {
	return &MirrorManager{
		cfg: cfg,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Fetch iterates through available mirrors for the architecture until it gets a successful response (200 OK or 206 Partial Content).
// If a mirror returns 404, it might still try the next mirror in case the mirror is out of sync, 
// though usually 404 means the file is actually missing.
func (m *MirrorManager) Fetch(arch, repo, filename string, reqHeaders http.Header) (*http.Response, error) {
	mirrors := m.cfg.Mirrors[arch]
	if len(mirrors) == 0 {
		return nil, fmt.Errorf("no upstream mirrors configured for architecture: %s", arch)
	}

	var lastErr error
	var lastStatus int

	for _, mirror := range mirrors {
		// Construct the upstream URL
		// Example: https://geo.mirror.pkgbuild.com/x86_64/core/linux-6.10-x86_64.pkg.tar.zst
		url := fmt.Sprintf("%s/%s/%s", mirror, repo, filename)

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			lastErr = err
			continue
		}

		// Forward Range requests and If-Modified-Since
		if rangeHdr := reqHeaders.Get("Range"); rangeHdr != "" {
			req.Header.Set("Range", rangeHdr)
		}
		if ims := reqHeaders.Get("If-Modified-Since"); ims != "" {
			req.Header.Set("If-Modified-Since", ims)
		}
		if etag := reqHeaders.Get("If-None-Match"); etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		
		req.Header.Set("User-Agent", "pacman-cache-proxy/1.0")

		resp, err := m.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		// 200 OK, 206 Partial Content, or 304 Not Modified are successes
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusNotModified {
			return resp, nil
		}

		// If 404, some mirrors might be out of date. We can optionally close and try next,
		// but let's remember the status.
		lastStatus = resp.StatusCode
		resp.Body.Close()
	}

	if lastErr != nil {
		return nil, fmt.Errorf("all mirrors failed, last error: %w", lastErr)
	}
	return nil, fmt.Errorf("all mirrors failed, last HTTP status: %d", lastStatus)
}
