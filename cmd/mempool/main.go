package main

import (
	"context"
	"flag"
	"math/big"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/ethclient/gethclient"
	gethlog "github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rpc"
)

// Minimal mempool monitor for BSC/BSC-like chains using go-ethereum v1.16.2.
// - Subscribes to pending transactions
// - Subscribes to pending logs (node must support pending logs over WS)
func main() {
	wsURL := getenvDefault("WS_URL", "")
	flag.StringVar(&wsURL, "ws", wsURL, "WebSocket endpoint, e.g. wss://bsc-node.example/ws")

	logLevel := getenvDefault("LOG_LEVEL", "info")
	logFormat := getenvDefault("LOG_FORMAT", "text")
	flag.StringVar(&logLevel, "log-level", logLevel, "log level: trace|debug|info|warn|error|crit")
	flag.StringVar(&logFormat, "log-format", logFormat, "log format: text|json")
	flag.Parse()

	setupLogger(logLevel, logFormat)

	if strings.TrimSpace(wsURL) == "" {
		gethlog.Crit("missing ws url", "hint", "Provide WS_URL env or -ws flag")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rpcClient, err := rpc.DialContext(ctx, wsURL)
	if err != nil {
		gethlog.Crit("failed to connect ws", "err", err)
	}
	defer rpcClient.Close()

	ethCl := ethclient.NewClient(rpcClient)
	gethCl := gethclient.New(rpcClient)

	gethlog.Info("connected", "ws", wsURL)

	// Subscribe to pending transactions (Geth-specific). This streams tx hashes.
	pendingHashesCh := make(chan common.Hash, 2048)
	pendingSub, err := gethCl.SubscribePendingTransactions(ctx, pendingHashesCh)
	if err != nil {
		gethlog.Crit("subscribe pending txs error", "err", err)
	}
	defer pendingSub.Unsubscribe()

	// Subscribe to logs (pending + mined as delivered by node). For PancakeSwap, you can filter by addresses or topics later.
	logsCh := make(chan types.Log, 1024)
	// Empty query subscribes to all logs; users should scope to relevant addresses/topics in production.
	query := ethereum.FilterQuery{
		Addresses: []common.Address{},
		Topics:    [][]common.Hash{},
		ToBlock:   big.NewInt(rpc.PendingBlockNumber.Int64()), // TODO: local geth bsc node doesn't support pending block number
	}
	logsSub, err := ethCl.SubscribeFilterLogs(ctx, query, logsCh)
	if err != nil {
		gethlog.Crit("subscribe logs error", "err", err)
	}
	defer logsSub.Unsubscribe()

	// Handle graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// Pump
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			gethlog.Warn("context cancelled")
			return
		case sig := <-sigCh:
			gethlog.Info("signal received", "signal", sig)
			return
		case err := <-pendingSub.Err():
			gethlog.Error("pending tx sub error", "err", err)
			return
		case err := <-logsSub.Err():
			gethlog.Error("logs sub error", "err", err)
			return
		case h := <-pendingHashesCh:
			// Minimal: print the hash. Optionally fetch details if needed.
			gethlog.Debug("pending tx", "hash", h)
		case lg := <-logsCh:
			// Note: Depending on the node, these may include pending and/or mined logs.
			// You can distinguish by checking BlockNumber==0 or Removed flag on reorgs.
			pendingHint := ""
			if lg.BlockNumber == 0 {
				pendingHint = "(pending)"
			}
			gethlog.Info("log", "tx", lg.TxHash, "addr", lg.Address, "topics", len(lg.Topics), "bn", lg.BlockNumber, "hint", pendingHint)
		case <-ticker.C:
			// Keep-alive tick for visibility
			head, err := ethCl.BlockNumber(ctx)
			if err == nil {
				gethlog.Debug("heartbeat", "head", head)
			}
		}
	}
}

func getenvDefault(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func setupLogger(level, format string) {
	lvl := gethlog.LevelInfo
	switch strings.ToLower(level) {
	case "trace":
		lvl = gethlog.LevelTrace
	case "debug":
		lvl = gethlog.LevelDebug
	case "warn", "warning":
		lvl = gethlog.LevelWarn
	case "error", "err":
		lvl = gethlog.LevelError
	case "crit":
		lvl = gethlog.LevelCrit
	}

	var handler = gethlog.LogfmtHandlerWithLevel(os.Stdout, lvl)
	if strings.ToLower(format) == "json" {
		handler = gethlog.JSONHandlerWithLevel(os.Stdout, lvl)
	}
	gethlog.SetDefault(gethlog.NewLogger(handler))
}
