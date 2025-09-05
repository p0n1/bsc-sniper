package sniper

import (
	"context"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	gethlog "github.com/ethereum/go-ethereum/log"

	"bsc-sniper/internal/builder"
	"bsc-sniper/internal/config"
)

// CreateDetectionHandler builds a mempool detection handler that bundles the target tx with our buy.
func CreateDetectionHandler(cfg *config.Config, ethCl *ethclient.Client, sender builder.Sender) func(ctx context.Context, txHash gethcommon.Hash, tx *gethtypes.Transaction, source string) {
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

		// Expand sender(s)
		senders := []builder.Sender{sender}
		if ms, ok := sender.(*builder.MultiSender); ok {
			senders = ms.Underlying()
		}

		var wg sync.WaitGroup
		for _, s := range senders {
			wg.Add(1)
			s := s
			go func() {
				defer wg.Done()
				sendToBuilder(ctx, cfg, ethCl, tx, s, rawTargetHex)
			}()
		}
		wg.Wait()
	}
}

// sendToBuilder builds the buy tx for the specific builder, prepares options and submits the bundle.
func sendToBuilder(ctx context.Context, cfg *config.Config, ethCl *ethclient.Client, baseTx *gethtypes.Transaction, s builder.Sender, rawTargetHex string) {
	builderAddr := gethcommon.HexToAddress(cfg.PuissantBuilderAddr)
	if s.Name() == "blockrazor" {
		builderAddr = gethcommon.HexToAddress(cfg.BlockRazorBuilderAddr)
	}

	buyRawHex, head, buyTx, err := BuildSniperBuyRaw(
		ctx, ethCl, cfg.ChainID, cfg.PrivKeyHex,
		gethcommon.HexToAddress(cfg.ExecutorAddr),
		cfg.UseAutoUnder,
		gethcommon.HexToAddress(cfg.TokenIn), gethcommon.HexToAddress(cfg.TokenOut),
		cfg.V3Fee, cfg.TipWei, builderAddr,
		cfg.TargetMaxInPerOutPriceX18, cfg.MaxIterations, cfg.TestValue,
		cfg.MinTradeAmountWei, cfg.GasPriceWei,
	)
	if err != nil {
		gethlog.Warn("build sniper buy failed", "builder", s.Name(), "err", err)
		return
	}

	maxBlock := head + 100
	maxTs := uint64(time.Now().Add(4 * time.Minute).Unix())
	opts := []builder.Option{
		builder.WithMaxBlockNumber(maxBlock),
		builder.WithMaxTimestamp(maxTs),
	}
	// Apply 48sp only for Puissant if provided
	if s.Name() == "puissant" && strings.TrimSpace(cfg.SPKeyHex) != "" {
		if sig, err := Compute48SPSignature([]*gethtypes.Transaction{baseTx, buyTx}, cfg.SPKeyHex); err == nil {
			opts = append(opts, builder.With48SoulPointSign(sig))
		} else {
			gethlog.Warn("compute 48sp signature failed", "err", err)
		}
	}

	if _, err := s.SendBundle(ctx, []string{rawTargetHex, buyRawHex}, opts...); err != nil {
		gethlog.Warn("send bundle failed", "builder", s.Name(), "err", err)
		return
	}
	gethlog.Info("sent bundle on detect", "builder", s.Name())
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
