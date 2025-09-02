package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"math/big"
	"os"
	"os/signal"
	"strings"
	"sync"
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
	cfg := parseConfig()

	setupLogger(cfg.LogLevel, cfg.LogFormat)

	if strings.TrimSpace(cfg.WSURL) == "" {
		gethlog.Crit("missing WS_URL/-ws for mempool watcher")
	}

	// Create HTTP client for tx building and fetching target txs
	ethCl, err := ethclient.DialContext(context.Background(), cfg.RPCURL)
	if err != nil {
		gethlog.Crit("connect rpc", "err", err)
	}
	defer ethCl.Close()

	// Builder client
	builder := executor.NewClient(cfg.BuilderURL)

	// Handler to react on target detections
	handler := createDetectionHandler(cfg, ethCl, builder)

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
		if err := sendTestBundle(ctx, cfg.RPCURL, cfg.BuilderURL, cfg.PrivKeyHex, cfg.SPKeyHex, cfg.TestTo, cfg.TestValue, cfg.ChainID); err != nil {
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

func sendTestBundle(ctx context.Context, rpcURL, builderURL, privKeyHex, spKeyHex, toAddrStr, valueWeiStr string, chainID uint64) error {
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
	opts := []executor.Option{
		executor.WithMaxBlockNumber(maxBlock),
		executor.WithMaxTimestamp(maxTs),
	}
	if strings.TrimSpace(spKeyHex) != "" {
		if sig, err := compute48SPSignature([]*gethtypes.Transaction{signedTx}, spKeyHex); err == nil {
			opts = append(opts, executor.With48SoulPointSign(sig))
		} else {
			gethlog.Warn("compute 48sp signature failed", "err", err)
		}
	}
	bundleHash, err := builder.SendBundle(ctx, []string{rawHex}, opts...)
	if err != nil {
		return err
	}

	gethlog.Info("sent test bundle", "bundleHash", bundleHash)
	return nil
}

// buildTransferRaw builds and signs a legacy transfer and returns the raw hex and current head.
func buildTransferRaw(ctx context.Context, ethCl *ethclient.Client, chainID uint64, privKeyHex, toAddrStr, valueWeiStr string) (string, uint64, *gethtypes.Transaction, error) {
	if !strings.HasPrefix(privKeyHex, "0x") {
		privKeyHex = "0x" + privKeyHex
	}

	toAddr := gethcommon.HexToAddress(toAddrStr)
	valueWei, ok := new(big.Int).SetString(valueWeiStr, 10)
	if !ok {
		return "", 0, nil, fmt.Errorf("invalid value wei")
	}

	signer := gethtypes.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(privKeyHex, "0x"))
	if err != nil {
		return "", 0, nil, err
	}

	fromAddr := crypto.PubkeyToAddress(pk.PublicKey)
	nonce, err := ethCl.PendingNonceAt(ctx, fromAddr)
	if err != nil {
		return "", 0, nil, err
	}

	gasPrice, err := ethCl.SuggestGasPrice(ctx)
	if err != nil {
		return "", 0, nil, err
	}

	head, err := ethCl.BlockNumber(ctx)
	if err != nil {
		return "", 0, nil, err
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
		return "", 0, nil, err
	}

	raw, err := signedTx.MarshalBinary()
	if err != nil {
		return "", 0, nil, err
	}

	return "0x" + strings.ToLower(hex.EncodeToString(raw)), head, signedTx, nil
}

// compute48SPSignature computes the 48SoulPoint signature over the ordered tx hashes.
func compute48SPSignature(txs []*gethtypes.Transaction, prvKeyHex string) (string, error) {
	if !strings.HasPrefix(prvKeyHex, "0x") {
		prvKeyHex = "0x" + prvKeyHex
	}
	prv, err := crypto.HexToECDSA(strings.TrimPrefix(prvKeyHex, "0x"))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	buf.Grow(len(txs) * 32)
	for _, tx := range txs {
		if tx == nil {
			continue
		}
		buf.Write(tx.Hash().Bytes())
	}
	sig, err := crypto.Sign(crypto.Keccak256(buf.Bytes()), prv)
	if err != nil {
		return "", err
	}
	return "0x" + strings.ToLower(hex.EncodeToString(sig)), nil
}

// Config holds application configuration derived from environment variables and flags.
type Config struct {
	WSURL          string
	RPCURL         string
	BuilderURL     string
	PCSV2Routers   string
	PCSV3NPMs      string
	PCSV3Routers   string
	TestTo         string
	TestValue      string
	PrivKeyHex     string
	SPKeyHex       string
	ChainID        uint64
	SendTest       bool
	BundleOnDetect bool
	LogLevel       string
	LogFormat      string
	WorkerCount    int
	WorkerQueue    int
}

// parseConfig reads environment defaults, binds CLI flags, applies sensible defaults, and returns Config.
func parseConfig() *Config {
	cfg := &Config{
		WSURL:          getenvDefault("WS_URL", ""),
		RPCURL:         getenvDefault("RPC_URL", ""),
		BuilderURL:     getenvDefault("BUILDER_URL", "https://puissant-builder.48.club"),
		PCSV2Routers:   getenvDefault("PCS_V2_ROUTERS", ""),
		PCSV3NPMs:      getenvDefault("PCS_V3_NPMS", ""),
		PCSV3Routers:   getenvDefault("PCS_V3_ROUTERS", ""),
		TestTo:         getenvDefault("TEST_TO", ""),
		TestValue:      getenvDefault("TEST_VALUE_WEI", "0"),
		PrivKeyHex:     getenvDefault("PRIVATE_KEY", ""),
		SPKeyHex:       getenvDefault("SP_PRIVATE_KEY", ""),
		ChainID:        getenvUint64Default("CHAIN_ID", 56),
		SendTest:       getenvBoolDefault("SEND_TEST", false),
		BundleOnDetect: getenvBoolDefault("BUNDLE_ON_DETECT", true),
		LogLevel:       getenvDefault("LOG_LEVEL", "info"),
		LogFormat:      getenvDefault("LOG_FORMAT", "text"),
		WorkerCount:    int(getenvUint64Default("WORKERS", 0)),
		WorkerQueue:    int(getenvUint64Default("WORKER_QUEUE", 0)),
	}

	flag.StringVar(&cfg.WSURL, "ws", cfg.WSURL, "WebSocket endpoint for mempool watcher")
	flag.StringVar(&cfg.RPCURL, "rpc", cfg.RPCURL, "HTTP RPC endpoint for building tx")
	flag.StringVar(&cfg.BuilderURL, "builder", cfg.BuilderURL, "Puissant Builder JSON-RPC URL")
	flag.StringVar(&cfg.PCSV2Routers, "pcs.v2.routers", cfg.PCSV2Routers, "CSV PCS V2 routers")
	flag.StringVar(&cfg.PCSV3NPMs, "pcs.v3.npms", cfg.PCSV3NPMs, "CSV PCS V3 NPMs")
	flag.StringVar(&cfg.PCSV3Routers, "pcs.v3.routers", cfg.PCSV3Routers, "CSV PCS V3 routers")
	flag.StringVar(&cfg.TestTo, "test.to", cfg.TestTo, "Recipient for test transfer")
	flag.StringVar(&cfg.TestValue, "test.value", cfg.TestValue, "Wei amount for test transfer")
	flag.StringVar(&cfg.PrivKeyHex, "key", cfg.PrivKeyHex, "Private key for signing test transfer")
	flag.StringVar(&cfg.SPKeyHex, "sp.key", cfg.SPKeyHex, "48SoulPoint member private key (optional)")
	flag.Uint64Var(&cfg.ChainID, "chain", cfg.ChainID, "Chain ID for signing (56 mainnet)")
	flag.BoolVar(&cfg.SendTest, "send-test", cfg.SendTest, "If true, send a test transfer via bundle on startup")
	flag.BoolVar(&cfg.BundleOnDetect, "bundle-on-detect", cfg.BundleOnDetect, "If true, on detected target tx, send [target, test] bundle")
	flag.StringVar(&cfg.LogLevel, "log-level", cfg.LogLevel, "log level: trace|debug|info|warn|error|crit")
	flag.StringVar(&cfg.LogFormat, "log-format", cfg.LogFormat, "log format: text|json")
	flag.IntVar(&cfg.WorkerCount, "workers", cfg.WorkerCount, "number of worker goroutines for pending tx processing (0=auto)")
	flag.IntVar(&cfg.WorkerQueue, "worker-queue", cfg.WorkerQueue, "queue capacity for pending tx processing jobs (0=auto)")
	flag.Parse()

	// Populate defaults for PCS addresses when not provided
	if strings.TrimSpace(cfg.PCSV2Routers) == "" {
		cfg.PCSV2Routers = defaultPCSV2RoutersCSV(cfg.ChainID)
	}
	if strings.TrimSpace(cfg.PCSV3NPMs) == "" || strings.TrimSpace(cfg.PCSV3Routers) == "" {
		defNPM, defRouter := defaultPCSV3CSV(cfg.ChainID)
		if strings.TrimSpace(cfg.PCSV3NPMs) == "" {
			cfg.PCSV3NPMs = defNPM
		}
		if strings.TrimSpace(cfg.PCSV3Routers) == "" {
			cfg.PCSV3Routers = defRouter
		}
	}

	return cfg
}

// createDetectionHandler builds a mempool detection handler that bundles the target tx with a self-transfer.
func createDetectionHandler(cfg *Config, ethCl *ethclient.Client, builder *executor.Client) func(ctx context.Context, txHash gethcommon.Hash, tx *gethtypes.Transaction, source string) {
	// Dedup map for target tx hashes
	var sentOnce sync.Map

	return func(ctx context.Context, txHash gethcommon.Hash, tx *gethtypes.Transaction, source string) {
		if !cfg.BundleOnDetect {
			return
		}
		if strings.TrimSpace(cfg.PrivKeyHex) == "" || strings.TrimSpace(cfg.TestTo) == "" || strings.TrimSpace(cfg.RPCURL) == "" {
			gethlog.Warn("bundle-on-detect skipped: missing PRIVATE_KEY/TEST_TO/RPC_URL")
			return
		}
		if _, loaded := sentOnce.LoadOrStore(txHash, struct{}{}); loaded {
			return
		}

		// Ensure we have the target tx object
		if tx == nil {
			var err error
			tx, _, err = ethCl.TransactionByHash(ctx, txHash)
			if err != nil || tx == nil {
				gethlog.Warn("fetch target tx failed", "hash", txHash, "err", err)
				return
			}
		}

		// Marshal target tx raw
		rawTarget, err := tx.MarshalBinary()
		if err != nil {
			gethlog.Warn("marshal target tx failed", "hash", txHash, "err", err)
			return
		}
		rawTargetHex := "0x" + strings.ToLower(hex.EncodeToString(rawTarget))

		// Build our transfer raw
		rawSelfHex, head, selfTx, err := buildTransferRaw(ctx, ethCl, cfg.ChainID, cfg.PrivKeyHex, cfg.TestTo, cfg.TestValue)
		if err != nil {
			gethlog.Warn("build transfer failed", "err", err)
			return
		}

		// Prepare 48SP signature if provided
		var opt48sp []executor.Option
		if strings.TrimSpace(cfg.SPKeyHex) != "" {
			if sig, err := compute48SPSignature([]*gethtypes.Transaction{tx, selfTx}, cfg.SPKeyHex); err == nil {
				opt48sp = append(opt48sp, executor.With48SoulPointSign(sig))
			} else {
				gethlog.Warn("compute 48sp signature failed", "err", err)
			}
		}

		// Submit bundle [target, self]
		maxBlock := head + 100
		maxTs := uint64(time.Now().Add(10 * time.Minute).Unix())
		opts := []executor.Option{
			executor.WithMaxBlockNumber(maxBlock),
			executor.WithMaxTimestamp(maxTs),
		}
		opts = append(opts, opt48sp...)
		bundleHash, err := builder.SendBundle(ctx, []string{rawTargetHex, rawSelfHex}, opts...)
		if err != nil {
			gethlog.Warn("send bundle on detect failed", "err", err, "tx", txHash)
			return
		}
		gethlog.Info("sent bundle on detect", "source", source, "target", txHash, "bundleHash", bundleHash)
	}
}

// defaultPCSV2RoutersCSV returns CSV of known PancakeSwap V2 router addresses for a chain.
func defaultPCSV2RoutersCSV(chainID uint64) string {
	// BSC mainnet
	if chainID == 56 {
		return "0x10ED43C718714eb63d5aA57B78B54704E256024E"
	}
	// BSC testnet
	if chainID == 97 {
		return "0x9Ac64Cc6e4415144C455BD8E4837Fea55603e5c3"
	}
	return ""
}

// defaultPCSV3CSV returns CSVs for NPM and Router for a chain.
func defaultPCSV3CSV(chainID uint64) (string, string) {
	// BSC mainnet defaults commonly used by Pancake V3 deployments
	if chainID == 56 {
		// NonfungiblePositionManager and V3 Router addresses
		return "0x46A15B0b27311cedF172AB29E4f4766fbE7F4364", "0x46A15B0b27311cedF172AB29E4f4766fbE7F4364"
	}
	// Unknown/varies on testnet; keep empty to force explicit config
	return "", ""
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
