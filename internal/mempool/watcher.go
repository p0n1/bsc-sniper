package mempool

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/ethclient/gethclient"
	gethlog "github.com/ethereum/go-ethereum/log"
	"github.com/ethereum/go-ethereum/rpc"

	"bsc-sniper/internal/detector"
)

// Options configures the mempool watcher.
type Options struct {
	WSURL        string
	PCSV2Routers string
	PCSV3NPMs    string
	PCSV3Routers string
	Handler      TargetHandler
	WorkerCount  int
	WorkerQueue  int
}

// Watcher monitors pending transactions and logs and uses detectors to find liquidity adds.
type Watcher struct {
	opts      Options
	rpcClient *rpc.Client
	ethCl     *ethclient.Client
	gethCl    *gethclient.Client
	detector  *detector.MultiDetector
	handler   TargetHandler

	processed uint64
	detected  uint64
	dropped   uint64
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

	// Worker/queue config
	workerCount := w.opts.WorkerCount
	if workerCount <= 0 {
		workerCount = 2 * runtime.NumCPU()
	}
	queueSize := w.opts.WorkerQueue
	if queueSize <= 0 {
		queueSize = 8192
	}

	// Subscribe to full pending transactions
	fullPendingCh := make(chan *types.Transaction, 4096)
	pendingSub, err := w.gethCl.SubscribeFullPendingTransactions(ctx, fullPendingCh)
	if err != nil {
		return err
	}
	defer pendingSub.Unsubscribe()

	// Worker pool
	jobs := make(chan *types.Transaction, queueSize)
	for i := 0; i < workerCount; i++ {
		go w.txWorker(ctx, i, jobs)
	}

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	lastTick := time.Now()
	var prevProcessed uint64

	for {
		select {
		case <-ctx.Done():
			gethlog.Warn("mempool watcher stopped: context cancelled")
			return nil
		case err := <-pendingSub.Err():
			return err
		case tx := <-fullPendingCh:
			// enqueue for workers; drop if full
			select {
			case jobs <- tx:
			default:
				atomic.AddUint64(&w.dropped, 1)
			}
		case <-ticker.C:
			if head, err := w.ethCl.BlockNumber(ctx); err == nil {
				now := time.Now()
				elapsed := now.Sub(lastTick)
				processed := atomic.LoadUint64(&w.processed)
				newProcessed := processed - prevProcessed
				pps := float64(newProcessed)
				if elapsed > 0 {
					pps = pps / elapsed.Seconds()
				}
				gethlog.Info("mempool heartbeat",
					"head", head,
					"txWorkers", workerCount,
					"queueLen", len(jobs),
					"queueCap", cap(jobs),
					"processed", processed,
					"detected", atomic.LoadUint64(&w.detected),
					"dropped", atomic.LoadUint64(&w.dropped),
					"pps", fmt.Sprintf("%.2f", pps),
				)
				lastTick = now
				prevProcessed = processed
			}
		}
	}
}

// txWorker processes pending transactions concurrently and records timing metrics.
func (w *Watcher) txWorker(ctx context.Context, id int, jobs <-chan *types.Transaction) {
	for {
		select {
		case <-ctx.Done():
			return
		case tx, ok := <-jobs:
			if !ok || tx == nil {
				return
			}
			start := time.Now()

			var fromPtr *common.Address
			if cid := tx.ChainId(); cid != nil && cid.Sign() > 0 {
				if signer := types.LatestSignerForChainID(cid); signer != nil {
					if from, err := types.Sender(signer, tx); err == nil {
						fromPtr = &from
					}
				}
			}

			if evt, ok := w.detector.FromPendingTx(ctx, tx, fromPtr); ok {
				atomic.AddUint64(&w.detected, 1)
				gethlog.Info("detected liquidity add (tx)", "ver", evt.Version, "tx", evt.TxHash, "txWorker", id, "durMicros", time.Since(start).Microseconds())
				if w.handler != nil {
					w.handler(ctx, tx.Hash(), tx, "pending_tx")
				}
			}

			atomic.AddUint64(&w.processed, 1)
		}
	}
}

// TargetHandler is invoked when a target liquidity add is detected.
// tx may be nil (e.g., when triggered from a log). The handler should fetch the tx by txHash if needed.
// source can be "pending_tx" or "log".
type TargetHandler func(ctx context.Context, txHash common.Hash, tx *types.Transaction, source string)
