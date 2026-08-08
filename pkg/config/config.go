package config

import (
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
			
			// Load mirrors for this arch, e.g., MIRRORS_X86_64
			envKey := "MIRRORS_" + strings.ToUpper(arch)
			mirrorsStr := getEnv(envKey, "")
			if mirrorsStr == "" {
				// Fallback defaults
				if arch == "x86_64" {
					mirrorsStr = "https://geo.mirror.pkgbuild.com,https://mirror.rackspace.com/archlinux"
				} else {
					mirrorsStr = "http://mirror.archlinuxarm.org"
				}
			}
			
			for _, m := range strings.Split(mirrorsStr, ",") {
				mirror := strings.TrimSpace(m)
				if mirror != "" {
					// Remove trailing slashes
					cfg.Mirrors[arch] = append(cfg.Mirrors[arch], strings.TrimRight(mirror, "/"))
				}
			}
		}
	}

	return cfg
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
