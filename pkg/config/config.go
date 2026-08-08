package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	Port          string
	EnabledArches map[string]bool
	Mirrors       map[string][]string
	DataDir       string
	SyncCron      string
}

func Load() *Config {
	cfg := &Config{
		Port:          getEnv("PORT", "8080"),
		DataDir:       getEnv("DATA_DIR", "./data"),
		SyncCron:      getEnv("SYNC_CRON", "@every 1h"),
		EnabledArches: make(map[string]bool),
		Mirrors:       make(map[string][]string),
	}

	arches := getEnv("ENABLED_ARCHES", "x86_64,aarch64")
	for _, a := range strings.Split(arches, ",") {
		arch := strings.TrimSpace(a)
		if arch != "" {
			cfg.EnabledArches[arch] = true
			
			archUpper := strings.ToUpper(arch)
			mirrorFile := getEnv("MIRRORLIST_"+archUpper, "")
			mirrorsStr := getEnv("MIRRORS_"+archUpper, "")

			var mirrorList []string

			// 1. Try reading from mirrorlist file if specified or if file path provided
			if mirrorFile != "" {
				mirrorList = parseMirrorlistFile(mirrorFile)
			} else if mirrorsStr != "" && (strings.HasPrefix(mirrorsStr, "/") || strings.HasPrefix(mirrorsStr, "./")) {
				mirrorList = parseMirrorlistFile(mirrorsStr)
			}

			// 2. If no mirrorlist file parsed, treat as comma-separated URLs
			if len(mirrorList) == 0 && mirrorsStr != "" {
				for _, m := range strings.Split(mirrorsStr, ",") {
					mirror := cleanMirrorURL(m)
					if mirror != "" {
						mirrorList = append(mirrorList, mirror)
					}
				}
			}

			// 3. Fallback defaults if nothing provided
			if len(mirrorList) == 0 {
				if arch == "x86_64" {
					mirrorList = []string{
						"https://geo.mirror.pkgbuild.com",
						"https://mirror.rackspace.com/archlinux",
					}
				} else {
					mirrorList = []string{
						"http://mirror.archlinuxarm.org",
					}
				}
			}

			cfg.Mirrors[arch] = mirrorList
		}
	}

	return cfg
}

func parseMirrorlistFile(filePath string) []string {
	file, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer file.Close()

	var mirrors []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if strings.HasPrefix(line, "Server") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				rawURL := strings.TrimSpace(parts[1])
				clean := cleanMirrorURL(rawURL)
				if clean != "" {
					mirrors = append(mirrors, clean)
				}
			}
		}
	}
	return mirrors
}

func cleanMirrorURL(raw string) string {
	m := strings.TrimSpace(raw)
	m = strings.ReplaceAll(m, "/$arch/$repo", "")
	m = strings.ReplaceAll(m, "/$repo/os/$arch", "")
	m = strings.ReplaceAll(m, "$arch/$repo", "")
	return strings.TrimRight(m, "/")
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func (c *Config) IsArchEnabled(arch string) bool {
	return c.EnabledArches[arch]
}

func (c *Config) IsRepoValidForArch(arch, repo string) bool {
	if !c.IsArchEnabled(arch) {
		return false
	}
	
	// Unsynced is always valid for local processing
	if repo == "unsynced" {
		return true
	}

	if arch == "x86_64" {
		valid := map[string]bool{"core": true, "extra": true, "multilib": true, "custom": true}
		return valid[repo]
	} else if arch == "aarch64" || arch == "armv7h" || arch == "armv6h" {
		valid := map[string]bool{"core": true, "extra": true, "alarm": true, "aur": true, "custom": true}
		return valid[repo]
	}
	return false
}
