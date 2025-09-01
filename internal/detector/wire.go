package detector

import (
	"context"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// MultiDetector fans out to V2 and V3
type MultiDetector struct {
	v2 *PCSV2Detector
	v3 *PCSV3Detector
}

func NewMultiDetector(v2RoutersCSV, v3NPMCSV, v3RoutersCSV string) *MultiDetector {
	return &MultiDetector{
		v2: NewPCSV2Detector(v2RoutersCSV),
		v3: NewPCSV3Detector(v3NPMCSV, v3RoutersCSV),
	}
}

func (m *MultiDetector) FromPendingTx(ctx context.Context, tx *types.Transaction, txFrom *common.Address) (*LiquidityEvent, bool) {
	if evt, ok := m.v2.FromPendingTx(ctx, tx, txFrom); ok {
		return evt, ok
	}
	if evt, ok := m.v3.FromPendingTx(ctx, tx, txFrom); ok {
		return evt, ok
	}
	return nil, false
}

func (m *MultiDetector) FromLog(ctx context.Context, lg types.Log) (*LiquidityEvent, bool) {
	if evt, ok := m.v2.FromLog(ctx, lg); ok {
		return evt, ok
	}
	if evt, ok := m.v3.FromLog(ctx, lg); ok {
		return evt, ok
	}
	return nil, false
}
