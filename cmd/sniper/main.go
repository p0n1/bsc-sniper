package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/ethclient"
	gethlog "github.com/ethereum/go-ethereum/log"

	"bsc-sniper/internal/builder"
	cfgpkg "bsc-sniper/internal/config"
	"bsc-sniper/internal/logging"
	"bsc-sniper/internal/mempool"
	"bsc-sniper/internal/sniper"
)

func main() {
	cfg := cfgpkg.Parse()

	logging.Setup(cfg.LogLevel, cfg.LogFormat)

	if strings.TrimSpace(cfg.WSURL) == "" {
		gethlog.Crit("missing WS_URL/-ws for mempool watcher")
	}

	// Create HTTP client for tx building and fetching target txs
	ethCl, err := ethclient.DialContext(context.Background(), cfg.RPCURL)
	if err != nil {
		gethlog.Crit("connect rpc", "err", err)
	}
	defer ethCl.Close()

	// Builder clients: Puissant + optional BlockRazor, wrapped in MultiSender
	puissant := builder.NewPuissantClient(cfg.PuissantURL)
	var sender builder.Sender = puissant
	if strings.TrimSpace(cfg.BlockRazorURL) != "" {
		br := builder.NewBlockRazorClient(cfg.BlockRazorURL, cfg.BlockRazorToken)
		sender = builder.NewMultiSender(puissant, br)
	}

	// Handler to react on target detections
	handler := sniper.CreateDetectionHandler(cfg, ethCl, sender)

	// Create watcher
	watcher := mempool.NewWatcher(mempool.Options{
		WSURL:        cfg.WSURL,
		PCSV2Routers: cfg.PCSV2Routers,
		PCSV3NPMs:    cfg.PCSV3NPMs,
		PCSV3Routers: cfg.PCSV3Routers,
		Handler:      handler,
		WorkerCount:  cfg.WorkerCount,
		WorkerQueue:  cfg.WorkerQueue,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// Optionally send a test transfer bundle at startup.
	if cfg.SendTest {
		if err := sniper.SendTestBundle(ctx, cfg.RPCURL, sender, cfg.PrivKeyHex, cfg.SPKeyHex, cfg.TestTo, cfg.TestValue, cfg.ChainID, cfg.GasPriceWei); err != nil {
			gethlog.Error("send test bundle failed", "err", err)
		}
	}

	// Start watcher (blocking)
	go func() {
		if err := watcher.Start(ctx); err != nil {
			gethlog.Error("mempool watcher error", "err", err)
			cancel()
		}
	}()

	<-sigCh
	gethlog.Info("signal received, shutting down")
	cancel()
	time.Sleep(200 * time.Millisecond)
}
