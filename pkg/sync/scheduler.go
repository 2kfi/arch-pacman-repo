package sync

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/arkan/pacman-cache/pkg/config"
	"github.com/go-co-op/gocron/v2"
)

type Scheduler struct {
	cfg   *config.Config
	sched gocron.Scheduler
}

func NewScheduler(cfg *config.Config) (*Scheduler, error) {
	s, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}

	return &Scheduler{
		cfg:   cfg,
		sched: s,
	}, nil
}

func (s *Scheduler) Start() error {
	// e.g. "@every 1h" or cron format
	// For simplicity with gocron v2, we'll parse it manually if it's duration based, 
	// or use standard cron strings. We'll assume a standard cron string like "0 * * * *" 
	// for hourly, or just use gocron's duration parsing.
	// Since we specified "0 * * * *" or similar in docker, we use CronJob.
	
	cronStr := s.cfg.SyncCron
	if strings.HasPrefix(cronStr, "@every") {
		// Fallback simple duration for demo:
		job, err := s.sched.NewJob(
			gocron.DurationJob(60*60*1000*1000*1000), // 1 hour
			gocron.NewTask(s.syncUnsyncedPackages),
		)
		if err != nil {
			log.Printf("Failed to schedule task: %v", err)
		} else {
			log.Printf("Scheduled sync task: %v", job.ID())
		}
	} else {
		// Try cron parsing
		job, err := s.sched.NewJob(
			gocron.CronJob(cronStr, false),
			gocron.NewTask(s.syncUnsyncedPackages),
		)
		if err != nil {
			log.Printf("Failed to schedule cron task: %v", err)
		} else {
			log.Printf("Scheduled sync cron task: %v", job.ID())
		}
	}

	s.sched.Start()
	return nil
}

func (s *Scheduler) syncUnsyncedPackages() {
	log.Println("Running background sync for unsynced packages...")
	
	baseUnsynced := filepath.Join(s.cfg.DataDir, "unsynced")
	
	for arch := range s.cfg.EnabledArches {
		archPath := filepath.Join(baseUnsynced, arch)
		if _, err := os.Stat(archPath); os.IsNotExist(err) {
			continue
		}

		// Look for .pkg.tar.zst files in unsynced directory
		files, err := filepath.Glob(filepath.Join(archPath, "*.pkg.tar.zst"))
		if err != nil || len(files) == 0 {
			continue
		}

		customRepoPath := filepath.Join(s.cfg.DataDir, "custom", arch)
		os.MkdirAll(customRepoPath, 0755)

		var movedFiles []string
		for _, file := range files {
			filename := filepath.Base(file)
			dest := filepath.Join(customRepoPath, filename)
			
			err := os.Rename(file, dest)
			if err != nil {
				log.Printf("Failed to move unsynced file %s: %v", file, err)
				continue
			}
			movedFiles = append(movedFiles, dest)

			// Also move signature if it exists
			sigFile := file + ".sig"
			if _, err := os.Stat(sigFile); err == nil {
				os.Rename(sigFile, dest+".sig")
			}
		}

		if len(movedFiles) > 0 {
			// Run repo-add
			dbPath := filepath.Join(customRepoPath, "custom.db.tar.gz")
			log.Printf("Running repo-add for %s with %d new files", arch, len(movedFiles))
			
			args := []string{dbPath}
			args = append(args, movedFiles...)
			
			cmd := exec.Command("repo-add", args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				log.Printf("repo-add failed for %s: %v", arch, err)
			}
		}
	}
}

func (s *Scheduler) Stop() {
	s.sched.Shutdown()
}
