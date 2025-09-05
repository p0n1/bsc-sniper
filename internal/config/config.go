package config

import (
	"os"
	"strings"

	kyaml "github.com/knadh/koanf/parsers/yaml"
	kconfmap "github.com/knadh/koanf/providers/confmap"
	kfile "github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Config holds application configuration loaded from a YAML file.
type Config struct {
	WSURL          string `koanf:"ws_url"`
	RPCURL         string `koanf:"rpc_url"`
	PuissantURL    string `koanf:"puissant_url"`
	PCSV2Routers   string `koanf:"pcs_v2_routers"`
	PCSV3NPMs      string `koanf:"pcs_v3_npms"`
	PCSV3Routers   string `koanf:"pcs_v3_routers"`
	TestTo         string `koanf:"test_to"`
	TestValue      string `koanf:"test_value_wei"`
	PrivKeyHex     string `koanf:"private_key"`
	SPKeyHex       string `koanf:"sp_private_key"`
	ChainID        uint64 `koanf:"chain_id"`
	GasPriceWei    string `koanf:"gas_price_wei"`
	SendTest       bool   `koanf:"send_test"`
	BundleOnDetect bool   `koanf:"bundle_on_detect"`
	LogLevel       string `koanf:"log_level"`
	LogFormat      string `koanf:"log_format"`
	WorkerCount    int    `koanf:"workers"`
	WorkerQueue    int    `koanf:"worker_queue"`

	// BlockRazor builder
	BlockRazorURL   string `koanf:"blockrazor_url"`
	BlockRazorToken string `koanf:"blockrazor_token"`

	// Sniper executor + swap params (flexible; keep test defaults externally)
	ExecutorAddr              string `koanf:"executor_address"`
	TokenIn                   string `koanf:"token_in"`
	TokenOut                  string `koanf:"token_out"`
	V3Fee                     uint64 `koanf:"v3_fee"`
	TipWei                    string `koanf:"tip_wei"`
	UseAutoUnder              bool   `koanf:"use_auto_under"`
	TargetMaxInPerOutPriceX18 string `koanf:"target_max_in_per_out_price_x18"`
	MaxIterations             uint64 `koanf:"max_iterations"`
	MinTradeAmountWei         string `koanf:"min_trade_amount_wei"`

	// Per-builder tip recipient addresses
	PuissantBuilderAddr   string `koanf:"puissant_builder_addr"`
	BlockRazorBuilderAddr string `koanf:"blockrazor_builder_addr"`
}

// Parse loads configuration from a YAML file, applying sensible defaults.
func Parse() *Config {
	// Defaults via confmap. YAML overrides these.
	k := koanf.New(".")

	defaults := map[string]interface{}{
		"ws_url":                          "",
		"rpc_url":                         "",
		"puissant_url":                    "https://puissant-builder.48.club",
		"pcs_v2_routers":                  "",
		"pcs_v3_npms":                     "",
		"pcs_v3_routers":                  "",
		"test_to":                         "",
		"test_value_wei":                  "0",
		"private_key":                     "",
		"sp_private_key":                  "",
		"chain_id":                        uint64(56),
		"gas_price_wei":                   "100000000",
		"send_test":                       false,
		"bundle_on_detect":                true,
		"blockrazor_url":                  "https://rpc.blockrazor.builders",
		"blockrazor_token":                "GEdD5mP4O4HIgti72JC1Cx72DTNfmrrGtjg7gJO2Lfj8nwg7xBCySvG1opkDsFxVS3YTY1163EpRhoHfG3WkORlffJO9JtUp",
		"log_level":                       "info",
		"log_format":                      "text",
		"workers":                         0,
		"worker_queue":                    0,
		"executor_address":                "0x6fd84e0C9fD393Fb9b634A1be4aEa5b3269a72f4",
		"token_in":                        "0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c",
		"token_out":                       "0x55d398326f99059fF775485246999027B3197955",
		"v3_fee":                          uint64(500),
		"tip_wei":                         "10000",
		"use_auto_under":                  true,
		"target_max_in_per_out_price_x18": "1200000000000000",
		"max_iterations":                  uint64(6),
		"min_trade_amount_wei":            "10000000000000",
		"puissant_builder_addr":           "0x4848489f0b2BEdd788c696e2D79b6b69D7484848",
		"blockrazor_builder_addr":         "0x1266C6bE60392A8Ff346E8d5ECCd3E69dD9c5F20",
	}
	_ = k.Load(kconfmap.Provider(defaults, "."), nil)

	// Try loading from common YAML paths. First found wins.
	var candidates = []string{
		"config.yaml",
		"sniper.yaml",
		"config/sniper.yaml",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			if err := k.Load(kfile.Provider(p), kyaml.Parser()); err == nil {
				break
			}
		}
	}

	cfg := new(Config)
	if err := k.Unmarshal("", cfg); err != nil {
		// On unmarshal error, still return defaults-based config
		cfg = &Config{}
		_ = k.Unmarshal("", cfg)
	}

	// Override sensitive fields from environment when present.
	if v := strings.TrimSpace(os.Getenv("PRIVATE_KEY")); v != "" {
		cfg.PrivKeyHex = v
	}
	if v := strings.TrimSpace(os.Getenv("SP_PRIVATE_KEY")); v != "" {
		cfg.SPKeyHex = v
	}

	// Populate defaults for PCS addresses when not provided (depends on ChainID)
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
