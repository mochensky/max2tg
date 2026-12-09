package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mochensky/max2tg/src"
)

var appLog = src.NewLogger("app")

const shutdownTimeout = 10 * time.Second

func main() {
	configPath := "data/config.yml"
	if len(os.Args) > 1 {
		configPath = os.Args[1]
	}

	app, err := src.LoadConfig(configPath)
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}
	cfg := app.Global

	if err := src.SetupLogger(cfg.Log, cfg.Timezone); err != nil {
		fmt.Printf("Failed to setup logger: %v\n", err)
		os.Exit(1)
	}
	defer src.CloseLogger()

	appLog.Infof("Starting %s...", src.GetVersionInfo())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	updateCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	latestVersion, updateAvailable, err := src.CheckForUpdates(updateCtx)
	cancel()

	if err != nil {
		appLog.Warnf("Failed to check for updates: %v", err)
	} else if updateAvailable {
		appLog.Infof("New version available: %s (current: %s). Download: https://github.com/mochensky/max2tg/releases/latest", latestVersion, src.AppVersion)
	} else {
		appLog.Infof("Application is up to date (%s)", src.AppVersion)
	}

	db, err := src.NewDatabase(cfg.DBPath)
	if err != nil {
		appLog.Errorf("Failed to initialize database: %v", err)
		return
	}
	defer db.Close()

	src.StartDownloadCleanup(cfg)

	appLog.Infof("Starting %d account(s)", len(app.Accounts))

	pollers := map[string]*src.TelegramPoller{}
	var bridges []*src.Bridge
	for _, account := range app.Accounts {
		accountID, err := db.Account(account.Name)
		if err != nil {
			appLog.Errorf("Failed to load account %s from database: %v", account.Name, err)
			continue
		}

		bridge := src.NewBridge(account, db, accountID)
		bridges = append(bridges, bridge)
		if account.TelegramToMax.Enabled {
			if pollers[account.Bot] == nil {
				pollers[account.Bot] = src.NewTelegramPoller(app.Bot(account.Bot))
			}
			pollers[account.Bot].Add(bridge)
		}

		go func(account *src.Config, bridge *src.Bridge) {
			src.UpdateClientVersions(account)
			if err := bridge.Start(); err != nil {
				account.Logger("app").Errorf("%v", err)
			}
		}(account, bridge)
	}

	for _, poller := range pollers {
		go poller.Run()
	}

	<-ctx.Done()
	stop()
	appLog.Infof("Stopping...")

	var wg sync.WaitGroup
	for _, bridge := range bridges {
		wg.Add(1)
		go func(bridge *src.Bridge) {
			defer wg.Done()
			bridge.Stop(shutdownTimeout)
		}(bridge)
	}
	wg.Wait()

	appLog.Infof("Stopped!")
}
