package main

import (
	"context"
	"flag"
	"fmt"
	"log"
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
	"github.com/ethereum/go-ethereum/rpc"
)

// Minimal mempool monitor for BSC/BSC-like chains using go-ethereum v1.16.2.
// - Subscribes to pending transactions
// - Subscribes to pending logs (node must support pending logs over WS)
func main() {
	wsURL := getenvDefault("WS_URL", "")
	flag.StringVar(&wsURL, "ws", wsURL, "WebSocket endpoint, e.g. wss://bsc-node.example/ws")
	flag.Parse()

	if strings.TrimSpace(wsURL) == "" {
		log.Fatalf("WS URL is required. Provide WS_URL env or -ws flag")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rpcClient, err := rpc.DialContext(ctx, wsURL)
	if err != nil {
		log.Fatalf("failed to connect ws: %v", err)
	}
	defer rpcClient.Close()

	ethCl := ethclient.NewClient(rpcClient)
	gethCl := gethclient.New(rpcClient)

	log.Printf("connected to %s", wsURL)

	// Subscribe to pending transactions (Geth-specific). This streams tx hashes.
	pendingHashesCh := make(chan common.Hash, 2048)
	pendingSub, err := gethCl.SubscribePendingTransactions(ctx, pendingHashesCh)
	if err != nil {
		log.Fatalf("subscribe pending txs error: %v", err)
	}
	defer pendingSub.Unsubscribe()

	// Subscribe to logs (pending + mined as delivered by node). For PancakeSwap, you can filter by addresses or topics later.
	logsCh := make(chan types.Log, 1024)
	// Empty query subscribes to all logs; users should scope to relevant addresses/topics in production.
	query := ethereum.FilterQuery{
		Addresses: []common.Address{},
		Topics:    [][]common.Hash{},
	}
	logsSub, err := ethCl.SubscribeFilterLogs(ctx, query, logsCh)
	if err != nil {
		log.Fatalf("subscribe logs error: %v", err)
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
			log.Printf("context cancelled")
			return
		case sig := <-sigCh:
			log.Printf("signal received: %v", sig)
			return
		case err := <-pendingSub.Err():
			log.Printf("pending tx sub error: %v", err)
			return
		case err := <-logsSub.Err():
			log.Printf("logs sub error: %v", err)
			return
		case h := <-pendingHashesCh:
			// Minimal: print the hash. Optionally fetch details if needed.
			log.Printf("pending tx %s", h.Hex())
		case lg := <-logsCh:
			// Note: Depending on the node, these may include pending and/or mined logs.
			// You can distinguish by checking BlockNumber==0 or Removed flag on reorgs.
			pendingHint := ""
			if lg.BlockNumber == 0 {
				pendingHint = "(pending)"
			}
			log.Printf("log %s addr=%s topics=%d bn=%d %s", lg.TxHash.Hex(), lg.Address.Hex(), len(lg.Topics), lg.BlockNumber, pendingHint)
		case <-ticker.C:
			// Keep-alive tick for visibility
			head, err := ethCl.BlockNumber(ctx)
			if err == nil {
				fmt.Printf("heartbeat: head=%d\n", head)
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
