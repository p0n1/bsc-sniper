package mempool

import (
	"context"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/ethclient/gethclient"
	gethlog "github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/tam/bsc-sniper/internal/detector"
)

// Options configures the mempool watcher.
type Options struct {
	WSURL        string
	PCSV2Routers string
	PCSV3NPMs    string
	PCSV3Routers string
	Handler      TargetHandler
}

// Watcher monitors pending transactions and logs and uses detectors to find liquidity adds.
type Watcher struct {
	opts      Options
	rpcClient *rpc.Client
	ethCl     *ethclient.Client
	gethCl    *gethclient.Client
	detector  *detector.MultiDetector
	handler   TargetHandler
}

func NewWatcher(opts Options) *Watcher { return &Watcher{opts: opts, handler: opts.Handler} }

// Start connects and starts streaming until context is cancelled or an error occurs.
func (w *Watcher) Start(ctx context.Context) error {
	if w.rpcClient != nil {
		return nil
	}

	cl, err := rpc.DialContext(ctx, w.opts.WSURL)
	if err != nil {
		return err
	}
	w.rpcClient = cl
	w.ethCl = ethclient.NewClient(cl)
	w.gethCl = gethclient.New(cl)
	w.detector = detector.NewMultiDetector(w.opts.PCSV2Routers, w.opts.PCSV3NPMs, w.opts.PCSV3Routers)

	gethlog.Info("mempool watcher connected", "ws", w.opts.WSURL)

	// Subscriptions
	pendingHashesCh := make(chan common.Hash, 2048)
	pendingSub, err := w.gethCl.SubscribePendingTransactions(ctx, pendingHashesCh)
	if err != nil {
		return err
	}
	defer pendingSub.Unsubscribe()

	// logsCh := make(chan types.Log, 1024)
	// query := ethereum.FilterQuery{
	// 	Addresses: []common.Address{},
	// 	Topics:    [][]common.Hash{},
	// 	ToBlock:   big.NewInt(rpc.PendingBlockNumber.Int64()),
	// }
	// logsSub, err := w.ethCl.SubscribeFilterLogs(ctx, query, logsCh)
	// if err != nil {
	// 	return err
	// }
	// defer logsSub.Unsubscribe()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			gethlog.Warn("mempool watcher stopped: context cancelled")
			return nil
		case err := <-pendingSub.Err():
			return err
		// case err := <-logsSub.Err():
		// 	return err
		case h := <-pendingHashesCh: // alchemy not working with pending tx subscription
			w.handlePendingTx(ctx, h)
		// case lg := <-logsCh:
		// 	continue
		// 	w.handleLog(ctx, lg)
		case <-ticker.C:
			if head, err := w.ethCl.BlockNumber(ctx); err == nil {
				gethlog.Debug("mempool heartbeat", "head", head)
			}
		}
	}
}

func (w *Watcher) handlePendingTx(ctx context.Context, h common.Hash) {
	tx, isPending, err := w.ethCl.TransactionByHash(ctx, h)
	if err == nil && tx != nil {
		var fromPtr *common.Address
		if cid := tx.ChainId(); cid != nil && cid.Sign() > 0 {
			if signer := types.LatestSignerForChainID(cid); signer != nil {
				if from, err := types.Sender(signer, tx); err == nil {
					fromPtr = &from
				}
			}
		}
		if evt, ok := w.detector.FromPendingTx(ctx, tx, fromPtr); ok {
			gethlog.Info("detected liquidity add (tx)", "ver", evt.Version, "tx", evt.TxHash, "isPending", isPending)
			if w.handler != nil && isPending {
				w.handler(ctx, h, tx, "pending_tx")
			}
		} else {
			gethlog.Debug("pending tx", "hash", h, "isPending", isPending)
		}
		return
	}
	gethlog.Info("pending tx", "hash", h, "err", err)
}

func (w *Watcher) handleLog(ctx context.Context, lg types.Log) {
	if evt, ok := w.detector.FromLog(ctx, lg); ok {
		gethlog.Info("detected liquidity add (log)", "ver", evt.Version, "tx", evt.TxHash, "addr", lg.Address)
		if w.handler != nil {
			w.handler(ctx, lg.TxHash, nil, "log")
		}
		return
	}
	pendingHint := ""
	if lg.BlockNumber == 0 {
		pendingHint = "(pending)"
	}
	gethlog.Debug("log", "tx", lg.TxHash, "addr", lg.Address, "topics", len(lg.Topics), "bn", lg.BlockNumber, "hint", pendingHint)
}

// TargetHandler is invoked when a target liquidity add is detected.
// tx may be nil (e.g., when triggered from a log). The handler should fetch the tx by txHash if needed.
// source can be "pending_tx" or "log".
type TargetHandler func(ctx context.Context, txHash common.Hash, tx *types.Transaction, source string)
