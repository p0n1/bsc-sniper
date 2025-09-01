package detector

import (
	"context"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// LiquidityEvent represents a detected liquidity add intent or log.
type LiquidityEvent struct {
	// Version indicates PCS version: 2 or 3
	Version int

	// Source identifies where we detected: "tx" or "log"
	Source string

	/// Transaction hash if available
	TxHash common.Hash

	// Pair/Pool and tokens if resolved (may be zero values for pending tx prior to creation)
	Token0     common.Address
	Token1     common.Address
	PoolOrPair common.Address

	// Raw carries the original object for advanced consumers
	Raw interface{}
}

// Detector consumes pending txs and logs and emits liquidity events.
type Detector interface {
	// FromPendingTx inspects a pending transaction and returns true if it looks like a liquidity add
	FromPendingTx(ctx context.Context, tx *types.Transaction, txFrom *common.Address) (*LiquidityEvent, bool)
	// FromLog inspects a log and returns true if it represents a liquidity add
	FromLog(ctx context.Context, lg types.Log) (*LiquidityEvent, bool)
}
