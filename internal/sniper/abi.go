package sniper

import (
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	gethlog "github.com/ethereum/go-ethereum/log"
)

// SniperExecutorABI is parsed once at init from a minimal ABI containing only
// the functions we need to pack calldata for.
var SniperExecutorABI abi.ABI

func init() {
	const minimalABI = `[
	  {
	    "type": "function",
	    "name": "executeV3BuyMaxUnderPriceAndTip",
	    "inputs": [
	      {
	        "name": "p",
	        "type": "tuple",
	        "components": [
	          {"name":"tokenIn","type":"address"},
	          {"name":"tokenOut","type":"address"},
	          {"name":"fee","type":"uint24"},
	          {"name":"sqrtPriceLimitX96","type":"uint160"},
	          {"name":"recipient","type":"address"},
	          {"name":"deadline","type":"uint256"},
	          {"name":"builder","type":"address"},
	          {"name":"targetMaxInPerOutPriceX18","type":"uint256"},
	          {"name":"maxIterations","type":"uint256"},
	          {"name":"minTradeAmountWei","type":"uint256"}
	        ]
	      }
	    ],
	    "outputs": [{"name":"amountOut","type":"uint256"}],
	    "stateMutability": "payable"
	  },
	  {
	    "type": "function",
	    "name": "executeV3ExactInputSingleAndTip",
	    "inputs": [
	      {
	        "name": "p",
	        "type": "tuple",
	        "components": [
	          {"name":"tokenIn","type":"address"},
	          {"name":"tokenOut","type":"address"},
	          {"name":"fee","type":"uint24"},
	          {"name":"amountIn","type":"uint256"},
	          {"name":"amountOutMin","type":"uint256"},
	          {"name":"sqrtPriceLimitX96","type":"uint160"},
	          {"name":"recipient","type":"address"},
	          {"name":"deadline","type":"uint256"},
	          {"name":"builder","type":"address"}
	        ]
	      }
	    ],
	    "outputs": [{"name":"amountOut","type":"uint256"}],
	    "stateMutability": "payable"
	  }
	]`

	parsed, err := abi.JSON(strings.NewReader(minimalABI))
	if err != nil {
		gethlog.Crit("parse minimal ABI", "err", err)
	}
	SniperExecutorABI = parsed
}
