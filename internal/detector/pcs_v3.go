package detector

import (
	"context"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// PancakeSwap V3 detection relies on NonfungiblePositionManager and Router V3 calls.
var (
	PCSV3NPMAddrs    = map[common.Address]struct{}{}
	PCSV3RouterAddrs = map[common.Address]struct{}{}

	// Function selectors
	sigMintV3              = computeMethodID("mint((address,address,uint24,int24,int24,uint256,uint256,uint256,uint256,address,uint256))")
	sigIncreaseLiquidityV3 = computeMethodID("increaseLiquidity((uint256,uint256,uint256,uint256,uint256,uint256))")

	// Events on NPM
	topicIncreaseLiquidityV3 = computeEventTopic("IncreaseLiquidity(uint256,uint128,uint256,uint256)")
	topicMintV3              = computeEventTopic("Mint(address,address,uint256,int24,int24,uint256,uint256,uint256)")
)

type PCSV3Detector struct {
	allowedNPM    map[common.Address]struct{}
	allowedRouter map[common.Address]struct{}
}

func NewPCSV3Detector(npmCSV, routerCSV string) *PCSV3Detector {
	return &PCSV3Detector{
		allowedNPM:    parseAddressesCSV(npmCSV),
		allowedRouter: parseAddressesCSV(routerCSV),
	}
}

func (d *PCSV3Detector) FromPendingTx(ctx context.Context, tx *types.Transaction, txFrom *common.Address) (*LiquidityEvent, bool) {
	to := tx.To()
	if to == nil {
		return nil, false
	}
	// Allow either NPM (mint/increase) or Router (exactInputSingle etc. not liquidity). Liquidity adds are on NPM.
	if !containsAddress(d.allowedNPM, *to) {
		return nil, false
	}
	input := tx.Data()
	if len(input) < 4 {
		return nil, false
	}
	var id [4]byte
	copy(id[:], input[:4])
	if id != sigMintV3 && id != sigIncreaseLiquidityV3 {
		return nil, false
	}
	evt := &LiquidityEvent{Version: 3, Source: "tx", TxHash: tx.Hash(), Raw: tx}
	return evt, true
}

func (d *PCSV3Detector) FromLog(ctx context.Context, lg types.Log) (*LiquidityEvent, bool) {
	if len(lg.Topics) == 0 {
		return nil, false
	}
	if lg.Topics[0] != topicIncreaseLiquidityV3 && lg.Topics[0] != topicMintV3 {
		return nil, false
	}
	evt := &LiquidityEvent{Version: 3, Source: "log", TxHash: lg.TxHash, PoolOrPair: lg.Address, Raw: lg}
	return evt, true
}
