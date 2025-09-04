package sniper

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	gethlog "github.com/ethereum/go-ethereum/log"

	"bsc-sniper/internal/builder"
	"bsc-sniper/internal/config"
)

// CreateDetectionHandler builds a mempool detection handler that bundles the target tx with our buy.
func CreateDetectionHandler(cfg *config.Config, ethCl *ethclient.Client, sender builder.Sender) func(ctx context.Context, txHash gethcommon.Hash, tx *gethtypes.Transaction, source string) {
	// Minimal ABI for the two functions we need
	const sniperABIJSON = `[{"type":"constructor","inputs":[{"name":"wbnb","type":"address","internalType":"address"},{"name":"pcsV2Router","type":"address","internalType":"address"},{"name":"pcsV3Router","type":"address","internalType":"address"},{"name":"quoterV2","type":"address","internalType":"address"},{"name":"initialOwner","type":"address","internalType":"address"}],"stateMutability":"nonpayable"},{"type":"receive","stateMutability":"payable"},{"type":"function","name":"PCS_V2_ROUTER","inputs":[],"outputs":[{"name":"","type":"address","internalType":"address"}],"stateMutability":"view"},{"type":"function","name":"PCS_V3_ROUTER","inputs":[],"outputs":[{"name":"","type":"address","internalType":"address"}],"stateMutability":"view"},{"type":"function","name":"QUOTER_V2","inputs":[],"outputs":[{"name":"","type":"address","internalType":"address"}],"stateMutability":"view"},{"type":"function","name":"WBNB","inputs":[],"outputs":[{"name":"","type":"address","internalType":"address"}],"stateMutability":"view"},{"type":"function","name":"executeV2SwapAndTip","inputs":[{"name":"p","type":"tuple","internalType":"struct SniperSwapExecutor.V2SwapParams","components":[{"name":"path","type":"address[]","internalType":"address[]"},{"name":"amountIn","type":"uint256","internalType":"uint256"},{"name":"amountOutMin","type":"uint256","internalType":"uint256"},{"name":"recipient","type":"address","internalType":"address"},{"name":"deadline","type":"uint256","internalType":"uint256"},{"name":"builder","type":"address","internalType":"address"}]}],"outputs":[],"stateMutability":"payable"},{"type":"function","name":"executeV3BuyMaxUnderPriceAndTip","inputs":[{"name":"p","type":"tuple","internalType":"struct SniperSwapExecutor.V3AutoUnderPriceParams","components":[{"name":"tokenIn","type":"address","internalType":"address"},{"name":"tokenOut","type":"address","internalType":"address"},{"name":"fee","type":"uint24","internalType":"uint24"},{"name":"sqrtPriceLimitX96","type":"uint160","internalType":"uint160"},{"name":"recipient","type":"address","internalType":"address"},{"name":"deadline","type":"uint256","internalType":"uint256"},{"name":"builder","type":"address","internalType":"address"},{"name":"targetMaxInPerOutPriceX18","type":"uint256","internalType":"uint256"},{"name":"maxIterations","type":"uint256","internalType":"uint256"},{"name":"minTradeAmountWei","type":"uint256","internalType":"uint256"}]}],"outputs":[{"name":"amountOut","type":"uint256","internalType":"uint256"}],"stateMutability":"payable"},{"type":"function","name":"executeV3ExactInputPathAndTip","inputs":[{"name":"p","type":"tuple","internalType":"struct SniperSwapExecutor.V3PathParams","components":[{"name":"path","type":"bytes","internalType":"bytes"},{"name":"tokenIn","type":"address","internalType":"address"},{"name":"amountIn","type":"uint256","internalType":"uint256"},{"name":"amountOutMin","type":"uint256","internalType":"uint256"},{"name":"recipient","type":"address","internalType":"address"},{"name":"deadline","type":"uint256","internalType":"uint256"},{"name":"builder","type":"address","internalType":"address"}]}],"outputs":[{"name":"amountOut","type":"uint256","internalType":"uint256"}],"stateMutability":"payable"},{"type":"function","name":"executeV3ExactInputSingleAndTip","inputs":[{"name":"p","type":"tuple","internalType":"struct SniperSwapExecutor.V3SingleParams","components":[{"name":"tokenIn","type":"address","internalType":"address"},{"name":"tokenOut","type":"address","internalType":"address"},{"name":"fee","type":"uint24","internalType":"uint24"},{"name":"amountIn","type":"uint256","internalType":"uint256"},{"name":"amountOutMin","type":"uint256","internalType":"uint256"},{"name":"sqrtPriceLimitX96","type":"uint160","internalType":"uint160"},{"name":"recipient","type":"address","internalType":"address"},{"name":"deadline","type":"uint256","internalType":"uint256"},{"name":"builder","type":"address","internalType":"address"}]}],"outputs":[{"name":"amountOut","type":"uint256","internalType":"uint256"}],"stateMutability":"payable"},{"type":"function","name":"isExecutor","inputs":[{"name":"","type":"address","internalType":"address"}],"outputs":[{"name":"","type":"bool","internalType":"bool"}],"stateMutability":"view"},{"type":"function","name":"owner","inputs":[],"outputs":[{"name":"","type":"address","internalType":"address"}],"stateMutability":"view"},{"type":"function","name":"setExecutor","inputs":[{"name":"executor","type":"address","internalType":"address"},{"name":"allowed","type":"bool","internalType":"bool"}],"outputs":[],"stateMutability":"nonpayable"},{"type":"function","name":"sweepNative","inputs":[{"name":"to","type":"address","internalType":"address"},{"name":"amount","type":"uint256","internalType":"uint256"}],"outputs":[],"stateMutability":"nonpayable"},{"type":"function","name":"sweepToken","inputs":[{"name":"token","type":"address","internalType":"address"},{"name":"to","type":"address","internalType":"address"},{"name":"amount","type":"uint256","internalType":"uint256"}],"outputs":[],"stateMutability":"nonpayable"},{"type":"function","name":"transferOwnership","inputs":[{"name":"newOwner","type":"address","internalType":"address"}],"outputs":[],"stateMutability":"nonpayable"},{"type":"event","name":"BuilderTipped","inputs":[{"name":"builder","type":"address","indexed":true,"internalType":"address"},{"name":"amount","type":"uint256","indexed":false,"internalType":"uint256"}],"anonymous":false},{"type":"event","name":"ExecutorUpdated","inputs":[{"name":"executor","type":"address","indexed":true,"internalType":"address"},{"name":"allowed","type":"bool","indexed":false,"internalType":"bool"}],"anonymous":false},{"type":"event","name":"OwnershipTransferred","inputs":[{"name":"previousOwner","type":"address","indexed":true,"internalType":"address"},{"name":"newOwner","type":"address","indexed":true,"internalType":"address"}],"anonymous":false},{"type":"event","name":"Swept","inputs":[{"name":"token","type":"address","indexed":true,"internalType":"address"},{"name":"to","type":"address","indexed":true,"internalType":"address"},{"name":"amount","type":"uint256","indexed":false,"internalType":"uint256"}],"anonymous":false},{"type":"event","name":"SweptNative","inputs":[{"name":"to","type":"address","indexed":true,"internalType":"address"},{"name":"amount","type":"uint256","indexed":false,"internalType":"uint256"}],"anonymous":false},{"type":"event","name":"V2SwapExecuted","inputs":[{"name":"caller","type":"address","indexed":true,"internalType":"address"},{"name":"path","type":"address[]","indexed":false,"internalType":"address[]"},{"name":"amountIn","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"minOut","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"recipient","type":"address","indexed":false,"internalType":"address"}],"anonymous":false},{"type":"event","name":"V3PathSwapExecuted","inputs":[{"name":"caller","type":"address","indexed":true,"internalType":"address"},{"name":"path","type":"bytes","indexed":false,"internalType":"bytes"},{"name":"amountIn","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"minOut","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"recipient","type":"address","indexed":false,"internalType":"address"}],"anonymous":false},{"type":"event","name":"V3SwapExecuted","inputs":[{"name":"caller","type":"address","indexed":true,"internalType":"address"},{"name":"tokenIn","type":"address","indexed":false,"internalType":"address"},{"name":"tokenOut","type":"address","indexed":false,"internalType":"address"},{"name":"fee","type":"uint24","indexed":false,"internalType":"uint24"},{"name":"amountIn","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"minOut","type":"uint256","indexed":false,"internalType":"uint256"},{"name":"recipient","type":"address","indexed":false,"internalType":"address"}],"anonymous":false},{"type":"error","name":"NotAuthorized","inputs":[]}]`

	abiParsed, err := abi.JSON(strings.NewReader(sniperABIJSON))
	if err != nil {
		gethlog.Crit("parse ABI", "err", err)
	}

	var sentOnce syncMap

	return func(ctx context.Context, txHash gethcommon.Hash, tx *gethtypes.Transaction, source string) {
		if !cfg.BundleOnDetect {
			return
		}
		if strings.TrimSpace(cfg.PrivKeyHex) == "" || strings.TrimSpace(cfg.RPCURL) == "" || strings.TrimSpace(cfg.ExecutorAddr) == "" {
			gethlog.Warn("bundle-on-detect skipped: missing PRIVATE_KEY/RPC_URL/EXECUTOR_ADDRESS")
			return
		}
		if !sentOnce.SetIfAbsent(txHash) {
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

		// Build our buy call to SniperSwapExecutor as the backrun tx (will be rebuilt per builder)
		buyRawHex, head, buyTx, err := BuildSniperBuyRaw(ctx, ethCl, cfg.ChainID, cfg.PrivKeyHex, gethcommon.HexToAddress(cfg.ExecutorAddr), abiParsed, cfg.UseAutoUnder, gethcommon.HexToAddress(cfg.TokenIn), gethcommon.HexToAddress(cfg.TokenOut), cfg.V3Fee, cfg.TipWei, gethcommon.HexToAddress(cfg.PuissantBuilderAddr), cfg.TargetMaxInPerOutPriceX18, cfg.MaxIterations, cfg.TestValue, cfg.MinTradeAmountWei, cfg.GasPriceWei)
		if err != nil {
			gethlog.Warn("build sniper buy failed", "err", err)
			return
		}

		// Prepare 48SP signature if provided
		var opt48sp []builder.Option
		if strings.TrimSpace(cfg.SPKeyHex) != "" {
			if sig, err := Compute48SPSignature([]*gethtypes.Transaction{tx, buyTx}, cfg.SPKeyHex); err == nil {
				opt48sp = append(opt48sp, builder.With48SoulPointSign(sig))
			} else {
				gethlog.Warn("compute 48sp signature failed", "err", err)
			}
		}

		// Submit bundle [target, self] per builder (distinct tip recipient)
		maxBlock := head + 100
		maxTs := uint64(time.Now().Add(4 * time.Minute).Unix())

		// If multi-sender, iterate; else just use single sender
		if ms, ok := sender.(*builder.MultiSender); ok {
			for _, s := range ms.Underlying() {
				builderAddr := gethcommon.HexToAddress(cfg.PuissantBuilderAddr)
				if s.Name() == "blockrazor" {
					builderAddr = gethcommon.HexToAddress(cfg.BlockRazorBuilderAddr)
				}
				buyRawHexB, _, buyTxB, err := BuildSniperBuyRaw(ctx, ethCl, cfg.ChainID, cfg.PrivKeyHex, gethcommon.HexToAddress(cfg.ExecutorAddr), abiParsed, cfg.UseAutoUnder, gethcommon.HexToAddress(cfg.TokenIn), gethcommon.HexToAddress(cfg.TokenOut), cfg.V3Fee, cfg.TipWei, builderAddr, cfg.TargetMaxInPerOutPriceX18, cfg.MaxIterations, cfg.TestValue, cfg.MinTradeAmountWei, cfg.GasPriceWei)
				if err != nil {
					gethlog.Warn("build sniper buy (per-builder) failed", "builder", s.Name(), "err", err)
					continue
				}
				opts := []builder.Option{
					builder.WithMaxBlockNumber(maxBlock),
					builder.WithMaxTimestamp(maxTs),
				}
				// Only apply 48sp signature to Puissant
				if s.Name() == "puissant" && len(opt48sp) > 0 {
					if strings.TrimSpace(cfg.SPKeyHex) != "" {
						if sig, err := Compute48SPSignature([]*gethtypes.Transaction{tx, buyTxB}, cfg.SPKeyHex); err == nil {
							opts = append(opts, builder.With48SoulPointSign(sig))
						}
					}
				}
				if _, err := s.SendBundle(ctx, []string{rawTargetHex, buyRawHexB}, opts...); err != nil {
					gethlog.Warn("send bundle (per-builder) failed", "builder", s.Name(), "err", err, "tx", txHash)
					continue
				}
				gethlog.Info("sent bundle on detect", "builder", s.Name(), "source", source, "target", txHash)
			}
			return
		}

		// Single sender fallback
		opts := []builder.Option{
			builder.WithMaxBlockNumber(maxBlock),
			builder.WithMaxTimestamp(maxTs),
		}
		opts = append(opts, opt48sp...)
		bundleHash, err := sender.SendBundle(ctx, []string{rawTargetHex, buyRawHex}, opts...)
		if err != nil {
			gethlog.Warn("send bundle on detect failed", "err", err, "tx", txHash)
			return
		}
		gethlog.Info("sent bundle on detect", "source", source, "target", txHash, "bundleHash", bundleHash)
	}
}

// syncMap is a tiny wrapper to avoid importing sync.Map here; it restricts usage.
type syncMap struct{ m map[gethcommon.Hash]struct{} }

func (s *syncMap) SetIfAbsent(k gethcommon.Hash) bool {
	if s.m == nil {
		s.m = make(map[gethcommon.Hash]struct{})
	}
	if _, ok := s.m[k]; ok {
		return false
	}
	s.m[k] = struct{}{}
	return true
}
