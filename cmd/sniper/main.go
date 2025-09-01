package main

import (
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"math/big"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	gethlog "github.com/ethereum/go-ethereum/log"

	"github.com/tam/bsc-sniper/internal/executor"
	"github.com/tam/bsc-sniper/internal/mempool"
)

func main() {
	// Flags
	var (
		wsURL      = getenvDefault("WS_URL", "")
		rpcURL     = getenvDefault("RPC_URL", "")
		builderURL = getenvDefault("BUILDER_URL", "https://puissant-builder.48.club")
		v2Routers  = getenvDefault("PCS_V2_ROUTERS", "")
		v3NPMs     = getenvDefault("PCS_V3_NPMS", "")
		v3Routers  = getenvDefault("PCS_V3_ROUTERS", "")
		testTo     = getenvDefault("TEST_TO", "")
		testValue  = getenvDefault("TEST_VALUE_WEI", "0")
		privKeyHex = getenvDefault("PRIVATE_KEY", "")
		chainID    = getenvUint64Default("CHAIN_ID", 56)
		sendTest   = getenvBoolDefault("SEND_TEST", false)
		logLevel   = getenvDefault("LOG_LEVEL", "info")
		logFormat  = getenvDefault("LOG_FORMAT", "text")
	)

	flag.StringVar(&wsURL, "ws", wsURL, "WebSocket endpoint for mempool watcher")
	flag.StringVar(&rpcURL, "rpc", rpcURL, "HTTP RPC endpoint for building tx")
	flag.StringVar(&builderURL, "builder", builderURL, "Puissant Builder JSON-RPC URL")
	flag.StringVar(&v2Routers, "pcs.v2.routers", v2Routers, "CSV PCS V2 routers")
	flag.StringVar(&v3NPMs, "pcs.v3.npms", v3NPMs, "CSV PCS V3 NPMs")
	flag.StringVar(&v3Routers, "pcs.v3.routers", v3Routers, "CSV PCS V3 routers")
	flag.StringVar(&testTo, "test.to", testTo, "Recipient for test transfer")
	flag.StringVar(&testValue, "test.value", testValue, "Wei amount for test transfer")
	flag.StringVar(&privKeyHex, "key", privKeyHex, "Private key for signing test transfer")
	flag.Uint64Var(&chainID, "chain", chainID, "Chain ID for signing (56 mainnet)")
	flag.BoolVar(&sendTest, "send-test", sendTest, "If true, send a test transfer via bundle on startup")
	flag.StringVar(&logLevel, "log-level", logLevel, "log level: trace|debug|info|warn|error|crit")
	flag.StringVar(&logFormat, "log-format", logFormat, "log format: text|json")
	flag.Parse()

	setupLogger(logLevel, logFormat)

	if strings.TrimSpace(wsURL) == "" {
		gethlog.Crit("missing WS_URL/-ws for mempool watcher")
	}

	// Create watcher
	watcher := mempool.NewWatcher(mempool.Options{
		WSURL:        wsURL,
		PCSV2Routers: v2Routers,
		PCSV3NPMs:    v3NPMs,
		PCSV3Routers: v3Routers,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// Optionally send a test transfer bundle at startup.
	if sendTest {
		if err := sendTestBundle(ctx, rpcURL, builderURL, privKeyHex, testTo, testValue, chainID); err != nil {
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

func sendTestBundle(ctx context.Context, rpcURL, builderURL, privKeyHex, toAddrStr, valueWeiStr string, chainID uint64) error {
	if strings.TrimSpace(rpcURL) == "" || strings.TrimSpace(builderURL) == "" || strings.TrimSpace(privKeyHex) == "" || strings.TrimSpace(toAddrStr) == "" {
		return fmt.Errorf("missing rpc/builder/key/to for test bundle")
	}

	if !strings.HasPrefix(privKeyHex, "0x") {
		privKeyHex = "0x" + privKeyHex
	}

	toAddr := gethcommon.HexToAddress(toAddrStr)
	valueWei, ok := new(big.Int).SetString(valueWeiStr, 10)
	if !ok {
		return fmt.Errorf("invalid test value wei")
	}

	ethCl, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return err
	}
	defer ethCl.Close()

	signer := gethtypes.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(privKeyHex, "0x"))
	if err != nil {
		return err
	}

	fromAddr := crypto.PubkeyToAddress(pk.PublicKey)
	nonce, err := ethCl.PendingNonceAt(ctx, fromAddr)
	if err != nil {
		return err
	}

	gasPrice, err := ethCl.SuggestGasPrice(ctx)
	if err != nil {
		return err
	}

	head, err := ethCl.BlockNumber(ctx)
	if err != nil {
		return err
	}

	tx := gethtypes.NewTx(&gethtypes.LegacyTx{
		Nonce:    nonce,
		To:       &toAddr,
		Value:    valueWei,
		Gas:      21000,
		GasPrice: gasPrice,
		Data:     nil,
	})

	signedTx, err := gethtypes.SignTx(tx, signer, pk)
	if err != nil {
		return err
	}

	raw, err := signedTx.MarshalBinary()
	if err != nil {
		return err
	}
	rawHex := "0x" + strings.ToLower(hex.EncodeToString(raw))

	builder := executor.NewClient(builderURL)
	maxBlock := head + 100
	maxTs := uint64(time.Now().Add(10 * time.Minute).Unix())
	bundleHash, err := builder.SendBundle(ctx, []string{rawHex},
		executor.WithMaxBlockNumber(maxBlock),
		executor.WithMaxTimestamp(maxTs),
	)
	if err != nil {
		return err
	}

	gethlog.Info("sent test bundle", "bundleHash", bundleHash)
	return nil
}

func getenvDefault(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func getenvUint64Default(key string, def uint64) uint64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	if n, ok := new(big.Int).SetString(v, 10); ok {
		return n.Uint64()
	}
	return def
}

func getenvBoolDefault(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	lv := strings.ToLower(strings.TrimSpace(v))
	return lv == "1" || lv == "true" || lv == "yes"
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
