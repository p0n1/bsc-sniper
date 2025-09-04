package config

import (
	"flag"
	"math/big"
	"os"
	"strings"
)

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
	GasPriceWei    string
	SendTest       bool
	BundleOnDetect bool
	LogLevel       string
	LogFormat      string
	WorkerCount    int
	WorkerQueue    int

	// BlockRazor builder
	BlockRazorURL   string
	BlockRazorToken string

	// Sniper executor + swap params (flexible; keep test defaults externally)
	ExecutorAddr              string
	TokenIn                   string
	TokenOut                  string
	V3Fee                     uint64
	TipWei                    string
	UseAutoUnder              bool
	TargetMaxInPerOutPriceX18 string
	MaxIterations             uint64
	MinTradeAmountWei         string

	// Per-builder tip recipient addresses
	PuissantBuilderAddr   string
	BlockRazorBuilderAddr string
}

// Parse reads environment defaults, binds CLI flags, applies sensible defaults, and returns Config.
func Parse() *Config {
	cfg := &Config{
		WSURL:                     getenvDefault("WS_URL", ""),
		RPCURL:                    getenvDefault("RPC_URL", ""),
		BuilderURL:                getenvDefault("BUILDER_URL", "https://puissant-builder.48.club"),
		PCSV2Routers:              getenvDefault("PCS_V2_ROUTERS", ""),
		PCSV3NPMs:                 getenvDefault("PCS_V3_NPMS", ""),
		PCSV3Routers:              getenvDefault("PCS_V3_ROUTERS", ""),
		TestTo:                    getenvDefault("TEST_TO", ""),
		TestValue:                 getenvDefault("TEST_VALUE_WEI", "0"),
		PrivKeyHex:                getenvDefault("PRIVATE_KEY", ""),
		SPKeyHex:                  getenvDefault("SP_PRIVATE_KEY", ""),
		ChainID:                   getenvUint64Default("CHAIN_ID", 56),
		GasPriceWei:               getenvDefault("GAS_PRICE_WEI", "100000000"),
		SendTest:                  getenvBoolDefault("SEND_TEST", false),
		BundleOnDetect:            getenvBoolDefault("BUNDLE_ON_DETECT", true),
		BlockRazorURL:             getenvDefault("BLOCKRAZOR_URL", "https://rpc.blockrazor.builders"),
		BlockRazorToken:           getenvDefault("BLOCKRAZOR_TOKEN", "GEdD5mP4O4HIgti72JC1Cx72DTNfmrrGtjg7gJO2Lfj8nwg7xBCySvG1opkDsFxVS3YTY1163EpRhoHfG3WkORlffJO9JtUp"),
		LogLevel:                  getenvDefault("LOG_LEVEL", "info"),
		LogFormat:                 getenvDefault("LOG_FORMAT", "text"),
		WorkerCount:               int(getenvUint64Default("WORKERS", 0)),
		WorkerQueue:               int(getenvUint64Default("WORKER_QUEUE", 0)),
		ExecutorAddr:              getenvDefault("EXECUTOR_ADDRESS", "0x6fd84e0C9fD393Fb9b634A1be4aEa5b3269a72f4"),
		TokenIn:                   getenvDefault("TOKEN_IN", "0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c"),
		TokenOut:                  getenvDefault("TOKEN_OUT", "0x55d398326f99059fF775485246999027B3197955"),
		V3Fee:                     getenvUint64Default("V3_FEE", 500),
		TipWei:                    getenvDefault("TIP_WEI", "10000"),
		UseAutoUnder:              getenvBoolDefault("USE_AUTO_UNDER", true),
		TargetMaxInPerOutPriceX18: getenvDefault("TARGET_MAX_IN_PER_OUT_PRICE_X18", "1200000000000000"),
		MaxIterations:             getenvUint64Default("MAX_ITERATIONS", 6),
		MinTradeAmountWei:         getenvDefault("MIN_TRADE_AMOUNT_WEI", "10000000000000"),
		PuissantBuilderAddr:       getenvDefault("PUISSANT_BUILDER_ADDR", "0x4848489f0b2BEdd788c696e2D79b6b69D7484848"),
		BlockRazorBuilderAddr:     getenvDefault("BLOCKRAZOR_BUILDER_ADDR", "0x1266C6bE60392A8Ff346E8d5ECCd3E69dD9c5F20"),
	}

	flag.StringVar(&cfg.WSURL, "ws", cfg.WSURL, "WebSocket endpoint for mempool watcher")
	flag.StringVar(&cfg.RPCURL, "rpc", cfg.RPCURL, "HTTP RPC endpoint for building tx")
	flag.StringVar(&cfg.BuilderURL, "builder", cfg.BuilderURL, "Puissant Builder JSON-RPC URL")
	flag.StringVar(&cfg.BlockRazorURL, "builder.blockrazor", cfg.BlockRazorURL, "BlockRazor Builder JSON-RPC URL (optional)")
	flag.StringVar(&cfg.BlockRazorToken, "builder.blockrazor.token", cfg.BlockRazorToken, "BlockRazor authorization token (optional)")
	flag.StringVar(&cfg.PCSV2Routers, "pcs.v2.routers", cfg.PCSV2Routers, "CSV PCS V2 routers")
	flag.StringVar(&cfg.PCSV3NPMs, "pcs.v3.npms", cfg.PCSV3NPMs, "CSV PCS V3 NPMs")
	flag.StringVar(&cfg.PCSV3Routers, "pcs.v3.routers", cfg.PCSV3Routers, "CSV PCS V3 routers")
	flag.StringVar(&cfg.TestTo, "test.to", cfg.TestTo, "Recipient for test transfer")
	flag.StringVar(&cfg.TestValue, "test.value", cfg.TestValue, "Wei amount for test transfer")
	flag.StringVar(&cfg.PrivKeyHex, "key", cfg.PrivKeyHex, "Private key for signing test transfer")
	flag.StringVar(&cfg.SPKeyHex, "sp.key", cfg.SPKeyHex, "48SoulPoint member private key (optional)")
	flag.Uint64Var(&cfg.ChainID, "chain", cfg.ChainID, "Chain ID for signing (56 mainnet)")
	flag.StringVar(&cfg.GasPriceWei, "gas.price.wei", cfg.GasPriceWei, "Override gas price in wei (legacy)")
	flag.BoolVar(&cfg.SendTest, "send-test", cfg.SendTest, "If true, send a test transfer via bundle on startup")
	flag.BoolVar(&cfg.BundleOnDetect, "bundle-on-detect", cfg.BundleOnDetect, "If true, on detected target tx, send [target, test] bundle")
	flag.StringVar(&cfg.LogLevel, "log-level", cfg.LogLevel, "log level: trace|debug|info|warn|error|crit")
	flag.StringVar(&cfg.LogFormat, "log-format", cfg.LogFormat, "log format: text|json")
	flag.IntVar(&cfg.WorkerCount, "workers", cfg.WorkerCount, "number of worker goroutines for pending tx processing (0=auto)")
	flag.IntVar(&cfg.WorkerQueue, "worker-queue", cfg.WorkerQueue, "queue capacity for pending tx processing jobs (0=auto)")
	flag.StringVar(&cfg.ExecutorAddr, "executor", cfg.ExecutorAddr, "SniperSwapExecutor contract address")
	flag.StringVar(&cfg.TokenIn, "token.in", cfg.TokenIn, "tokenIn address (WBNB for tests)")
	flag.StringVar(&cfg.TokenOut, "token.out", cfg.TokenOut, "tokenOut address (USDT for tests)")
	flag.Uint64Var(&cfg.V3Fee, "v3.fee", cfg.V3Fee, "V3 pool fee tier (e.g. 500)")
	flag.StringVar(&cfg.TipWei, "tip.wei", cfg.TipWei, "Native tip in wei to pass with call")
	flag.BoolVar(&cfg.UseAutoUnder, "use.auto", cfg.UseAutoUnder, "Use executeV3BuyMaxUnderPriceAndTip when true; else single swap")
	flag.StringVar(&cfg.TargetMaxInPerOutPriceX18, "price.maxInPerOut.x18", cfg.TargetMaxInPerOutPriceX18, "Max avg execution price: amountIn*1e18/amountOut")
	flag.Uint64Var(&cfg.MaxIterations, "price.iter", cfg.MaxIterations, "Max iterations for binary search (0=default)")
	flag.StringVar(&cfg.MinTradeAmountWei, "min.trade.amount.wei", cfg.MinTradeAmountWei, "Min trade amount in wei")
	flag.StringVar(&cfg.PuissantBuilderAddr, "tip.puissant", cfg.PuissantBuilderAddr, "Tip recipient address for Puissant")
	flag.StringVar(&cfg.BlockRazorBuilderAddr, "tip.blockrazor", cfg.BlockRazorBuilderAddr, "Tip recipient address for BlockRazor")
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
