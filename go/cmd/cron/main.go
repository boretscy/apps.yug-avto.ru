package main

import (
	"log"
	"sync/atomic"

	"github.com/robfig/cron/v3"

	"github.com/yugavto/apps/config"
	"github.com/yugavto/apps/internal/cis"
	"github.com/yugavto/apps/pkg/autocrm"
	"github.com/yugavto/apps/pkg/db"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database, err := db.Connect(db.Config{
		Host: cfg.DBHost, Port: cfg.DBPort,
		User: cfg.DBUser, Password: cfg.DBPassword, Name: cfg.DBName,
	})
	if err != nil {
		log.Fatalf("db: %v", err)
	}

	crm := autocrm.NewClient(cfg.AutoCRMBaseURL, cfg.AutoCRMAPIKey)
	cisSvc := cis.NewService(database, crm, cfg.ImageUploadDir, cfg.ImageBaseURL, cfg.ONNXModelPath)
	if err := cisSvc.Init(); err != nil {
		log.Fatalf("cis init: %v", err)
	}

	c := cron.New(cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)))

	var isProcessingImages atomic.Bool
	var needBrandsModelsSync atomic.Bool

	runSync := func() {
		if needBrandsModelsSync.CompareAndSwap(true, false) {
			log.Println("CIS brands/models daily sync start")
			brands, err := cisSvc.SyncBrandsWithItems("new")
			if err != nil {
				log.Printf("brands sync error: %v", err)
			} else {
				for _, b := range brands {
					if err := cisSvc.SyncModels(b.ID, "new"); err != nil {
						log.Printf("models sync %d error: %v", b.ID, err)
					}
				}
				log.Println("brands/models sync done")
			}
		}

		log.Println("CIS new vehicles sync start")
		newResult, err := cisSvc.SyncNewVehicles()
		if err != nil {
			log.Printf("new vehicles sync error: %v", err)
		} else {
			log.Printf("new: %d ok, %d err", newResult.OK, newResult.Errors)
		}

		usedResult, err := cisSvc.SyncUsedVehicles()
		if err != nil {
			log.Printf("used vehicles sync error (non-fatal): %v", err)
		} else {
			log.Printf("used: %d ok, %d err", usedResult.OK, usedResult.Errors)
		}

		ok, err := cisSvc.IsOK()
		if err != nil {
			log.Printf("isok error: %v", err)
			return
		}
		if ok {
			if err := cisSvc.ToggleTables(); err != nil {
				log.Printf("toggle error: %v", err)
				return
			}
			log.Println("tables toggled")

			go func() {
				if !isProcessingImages.CompareAndSwap(false, true) {
					log.Println("images processing already in progress, skipping")
					return
				}
				defer isProcessingImages.Store(false)
				if err := cisSvc.ProcessImages(); err != nil {
					log.Printf("process images error: %v", err)
				}
			}()
		}
	}

	var isSyncing atomic.Bool
	safeRunSync := func() {
		if !isSyncing.CompareAndSwap(false, true) {
			log.Println("CIS sync already running, skipping")
			return
		}
		defer isSyncing.Store(false)
		runSync()
	}

	c.AddFunc("@every 2m", safeRunSync)
	go safeRunSync()

	c.AddFunc("0 6 * * *", func() {
		log.Println("CIS brands/models daily sync scheduled for next sync cycle")
		needBrandsModelsSync.Store(true)
	})

	c.AddFunc("0 4 * * *", func() {
		deleted, err := cisSvc.CleanupOldSearchLogs()
		if err != nil {
			log.Printf("search logs cleanup error: %v", err)
		} else if deleted > 0 {
			log.Printf("search logs cleanup: deleted %d rows", deleted)
		}
	})

	// go cisSvc.StartBackgroundRefresher()

	c.Start()
	log.Println("cron worker started")
	select {}
}
