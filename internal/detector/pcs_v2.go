package detector

import (
	"context"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// PancakeSwap V2 constants (allow override via config outside)
var (
	// Common PCS V2 Router on BSC mainnet: 0x10ED43C7... (verify/override externally)
	PCSV2RouterAddrs = map[common.Address]struct{}{}

	// Method selectors
	sigAddLiquidity         = computeMethodID("addLiquidity(address,address,uint256,uint256,uint256,uint256,address,uint256)")
	sigAddLiquidityETH      = computeMethodID("addLiquidityETH(address,uint256,uint256,uint256,address,uint256)")
	sigAddLiquidityTokenETH = computeMethodID("addLiquidityAVAX(address,uint256,uint256,uint256,address,uint256)") // placeholder for chains that use AVAX/WETH names

	// V2 Pair Mint event topic
	topicV2Mint = computeEventTopic("Mint(address,uint256,uint256)")
)

type PCSV2Detector struct {
	allowedRouters map[common.Address]struct{}
}

func NewPCSV2Detector(routersCSV string) *PCSV2Detector {
	allowed := parseAddressesCSV(routersCSV)
	return &PCSV2Detector{allowedRouters: allowed}
}

func (d *PCSV2Detector) FromPendingTx(ctx context.Context, tx *types.Transaction, txFrom *common.Address) (*LiquidityEvent, bool) {
	to := tx.To()
	if to == nil {
		return nil, false
	}
	if !containsAddress(d.allowedRouters, *to) {
		return nil, false
	}

	input := tx.Data()
	if len(input) < 4 {
		return nil, false
	}
	var id [4]byte
	copy(id[:], input[:4])
	if id != sigAddLiquidity && id != sigAddLiquidityETH && id != sigAddLiquidityTokenETH {
		return nil, false
	}
	evt := &LiquidityEvent{Version: 2, Source: "tx", TxHash: tx.Hash(), Raw: tx}
	return evt, true
}

func (d *PCSV2Detector) FromLog(ctx context.Context, lg types.Log) (*LiquidityEvent, bool) {
	if len(lg.Topics) == 0 {
		return nil, false
	}
	if lg.Topics[0] != topicV2Mint {
		return nil, false
	}
	evt := &LiquidityEvent{Version: 2, Source: "log", TxHash: lg.TxHash, PoolOrPair: lg.Address, Raw: lg}
	return evt, true
}
