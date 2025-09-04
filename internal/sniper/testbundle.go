package sniper

import (
	"context"
	"strings"
	"time"

	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	gethlog "github.com/ethereum/go-ethereum/log"

	"bsc-sniper/internal/builder"
)

// SendTestBundle builds a simple transfer and sends it via builder as a bundle.
func SendTestBundle(ctx context.Context, rpcURL string, sender builder.Sender, privKeyHex, spKeyHex, toAddrStr, valueWeiStr string, chainID uint64, gasPriceWei string) error {
	if strings.TrimSpace(rpcURL) == "" || strings.TrimSpace(privKeyHex) == "" || strings.TrimSpace(toAddrStr) == "" {
		return errorsNew("missing rpc/key/to for test bundle")
	}

	ethCl, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return err
	}
	defer ethCl.Close()

	rawHex, head, signedTx, err := BuildTransferRaw(ctx, ethCl, chainID, privKeyHex, toAddrStr, valueWeiStr, gasPriceWei)
	if err != nil {
		return err
	}

	maxBlock := head + 100
	maxTs := uint64(time.Now().Add(4 * time.Minute).Unix())
	opts := []builder.Option{
		builder.WithMaxBlockNumber(maxBlock),
		builder.WithMaxTimestamp(maxTs),
	}
	if strings.TrimSpace(spKeyHex) != "" {
		if sig, err := Compute48SPSignature([]*gethtypes.Transaction{signedTx}, spKeyHex); err == nil {
			opts = append(opts, builder.With48SoulPointSign(sig))
		} else {
			gethlog.Warn("compute 48sp signature failed", "err", err)
		}
	}
	bundleHash, err := sender.SendBundle(ctx, []string{rawHex}, opts...)
	if err != nil {
		return err
	}

	gethlog.Info("sent test bundle", "bundleHash", bundleHash, "to", gethcommon.HexToAddress(toAddrStr))
	return nil
}
