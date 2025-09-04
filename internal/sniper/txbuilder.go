package sniper

import (
	"context"
	"encoding/hex"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// BuildTransferRaw builds and signs a legacy transfer and returns the raw hex and current head.
func BuildTransferRaw(ctx context.Context, ethCl *ethclient.Client, chainID uint64, privKeyHex, toAddrStr, valueWeiStr, gasPriceOverrideWei string) (string, uint64, *gethtypes.Transaction, error) {
	if !strings.HasPrefix(privKeyHex, "0x") {
		privKeyHex = "0x" + privKeyHex
	}

	toAddr := gethcommon.HexToAddress(toAddrStr)
	valueWei, ok := new(big.Int).SetString(valueWeiStr, 10)
	if !ok {
		return "", 0, nil, ErrInvalidAmount
	}

	signer := gethtypes.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(privKeyHex, "0x"))
	if err != nil {
		return "", 0, nil, err
	}

	fromAddr := crypto.PubkeyToAddress(pk.PublicKey)
	nonce, err := ethCl.PendingNonceAt(ctx, fromAddr)
	if err != nil {
		return "", 0, nil, err
	}

	var gasPrice *big.Int
	if s := strings.TrimSpace(gasPriceOverrideWei); s != "" {
		gp := new(big.Int)
		if _, ok := gp.SetString(s, 10); !ok {
			return "", 0, nil, errorsNew("invalid gas price")
		}
		gasPrice = gp
	} else {
		var err error
		gasPrice, err = ethCl.SuggestGasPrice(ctx)
		if err != nil {
			return "", 0, nil, err
		}
	}

	head, err := ethCl.BlockNumber(ctx)
	if err != nil {
		return "", 0, nil, err
	}

	tx := gethtypes.NewTx(&gethtypes.LegacyTx{
		Nonce:    nonce,
		To:       &toAddr,
		Value:    valueWei,
		Gas:      21000,
		GasPrice: gasPrice,
		Data:     nil,
	})

	signedTx, err := gethtypes.SignTx(tx, signer, pk)
	if err != nil {
		return "", 0, nil, err
	}

	raw, err := signedTx.MarshalBinary()
	if err != nil {
		return "", 0, nil, err
	}

	return "0x" + strings.ToLower(hex.EncodeToString(raw)), head, signedTx, nil
}

// Errors
var (
	ErrInvalidAmount = errorsNew("invalid amount")
)

// errorsNew isolates the dependency to keep the file simple.
func errorsNew(msg string) error { return &simpleErr{s: msg} }

type simpleErr struct{ s string }

func (e *simpleErr) Error() string { return e.s }

// BuildSniperBuyRaw builds and signs a transaction to call the SniperSwapExecutor with either
// executeV3BuyMaxUnderPriceAndTip (auto mode) or executeV3ExactInputSingleAndTip (single mode).
func BuildSniperBuyRaw(ctx context.Context, ethCl *ethclient.Client, chainID uint64, privKeyHex string, executor gethcommon.Address,
	abiParsed abi.ABI, useAuto bool, tokenIn, tokenOut gethcommon.Address, v3Fee uint64, tipWei string,
	puissantOrOtherBuilder gethcommon.Address, targetMaxInPerOutPriceX18 string, maxIterations uint64, testValue string, minTradeAmountWei string, gasPriceOverrideWei string) (string, uint64, *gethtypes.Transaction, error) {
	if !strings.HasPrefix(privKeyHex, "0x") {
		privKeyHex = "0x" + privKeyHex
	}

	pk, err := crypto.HexToECDSA(strings.TrimPrefix(privKeyHex, "0x"))
	if err != nil {
		return "", 0, nil, err
	}
	fromAddr := crypto.PubkeyToAddress(pk.PublicKey)

	nonce, err := ethCl.PendingNonceAt(ctx, fromAddr)
	if err != nil {
		return "", 0, nil, err
	}

	var gasPrice *big.Int
	if s := strings.TrimSpace(gasPriceOverrideWei); s != "" {
		gp := new(big.Int)
		if _, ok := gp.SetString(s, 10); !ok {
			return "", 0, nil, errorsNew("invalid gas price")
		}
		gasPrice = gp
	} else {
		var err error
		gasPrice, err = ethCl.SuggestGasPrice(ctx)
		if err != nil {
			return "", 0, nil, err
		}
	}

	head, err := ethCl.BlockNumber(ctx)
	if err != nil {
		return "", 0, nil, err
	}

	deadline := Deadline(3 * time.Minute)
	recipient := fromAddr

	type v3SingleParams struct {
		TokenIn           gethcommon.Address `abi:"tokenIn"`
		TokenOut          gethcommon.Address `abi:"tokenOut"`
		Fee               *big.Int           `abi:"fee"`
		AmountIn          *big.Int           `abi:"amountIn"`
		AmountOutMin      *big.Int           `abi:"amountOutMin"`
		SqrtPriceLimitX96 *big.Int           `abi:"sqrtPriceLimitX96"`
		Recipient         gethcommon.Address `abi:"recipient"`
		Deadline          *big.Int           `abi:"deadline"`
		Builder           gethcommon.Address `abi:"builder"`
	}

	type v3AutoUnderParams struct {
		TokenIn                   gethcommon.Address `abi:"tokenIn"`
		TokenOut                  gethcommon.Address `abi:"tokenOut"`
		Fee                       *big.Int           `abi:"fee"`
		SqrtPriceLimitX96         *big.Int           `abi:"sqrtPriceLimitX96"`
		Recipient                 gethcommon.Address `abi:"recipient"`
		Deadline                  *big.Int           `abi:"deadline"`
		Builder                   gethcommon.Address `abi:"builder"`
		TargetMaxInPerOutPriceX18 *big.Int           `abi:"targetMaxInPerOutPriceX18"`
		MaxIterations             *big.Int           `abi:"maxIterations"`
		MinTradeAmountWei         *big.Int           `abi:"minTradeAmountWei"`
	}

	var calldata []byte
	if useAuto {
		p := v3AutoUnderParams{
			TokenIn:                   tokenIn,
			TokenOut:                  tokenOut,
			Fee:                       new(big.Int).SetUint64(v3Fee),
			SqrtPriceLimitX96:         new(big.Int).SetUint64(0),
			Recipient:                 recipient,
			Deadline:                  deadline,
			Builder:                   puissantOrOtherBuilder,
			TargetMaxInPerOutPriceX18: UintStr(targetMaxInPerOutPriceX18),
			MaxIterations:             new(big.Int).SetUint64(maxIterations),
			MinTradeAmountWei:         UintStr(minTradeAmountWei),
		}
		var err error
		calldata, err = abiParsed.Pack("executeV3BuyMaxUnderPriceAndTip", p)
		if err != nil {
			return "", 0, nil, err
		}
	} else {
		p := v3SingleParams{
			TokenIn:           tokenIn,
			TokenOut:          tokenOut,
			Fee:               new(big.Int).SetUint64(v3Fee),
			AmountIn:          UintStr(testValue),
			AmountOutMin:      new(big.Int).SetUint64(0),
			SqrtPriceLimitX96: new(big.Int).SetUint64(0),
			Recipient:         recipient,
			Deadline:          deadline,
			Builder:           puissantOrOtherBuilder,
		}
		var err error
		calldata, err = abiParsed.Pack("executeV3ExactInputSingleAndTip", p)
		if err != nil {
			return "", 0, nil, err
		}
	}

	// Attach tip value
	ipt := UintStr(tipWei)

	// Gas limit: keep simple
	gas := uint64(3000000)

	tx := gethtypes.NewTx(&gethtypes.LegacyTx{
		Nonce:    nonce,
		To:       &executor,
		Value:    ipt,
		Gas:      gas,
		GasPrice: gasPrice,
		Data:     calldata,
	})

	signer := gethtypes.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	signedTx, err := gethtypes.SignTx(tx, signer, pk)
	if err != nil {
		return "", 0, nil, err
	}

	raw, err := signedTx.MarshalBinary()
	if err != nil {
		return "", 0, nil, err
	}
	return "0x" + strings.ToLower(hex.EncodeToString(raw)), head, signedTx, nil
}
