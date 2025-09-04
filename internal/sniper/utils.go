package sniper

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"strings"
	"time"

	gethcommon "github.com/ethereum/go-ethereum/common"
	gethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Compute48SPSignature computes the 48SoulPoint signature over the ordered tx hashes.
func Compute48SPSignature(txs []*gethtypes.Transaction, prvKeyHex string) (string, error) {
	if !strings.HasPrefix(prvKeyHex, "0x") {
		prvKeyHex = "0x" + prvKeyHex
	}
	prv, err := crypto.HexToECDSA(strings.TrimPrefix(prvKeyHex, "0x"))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	buf.Grow(len(txs) * 32)
	for _, tx := range txs {
		if tx == nil {
			continue
		}
		buf.Write(tx.Hash().Bytes())
	}
	sig, err := crypto.Sign(crypto.Keccak256(buf.Bytes()), prv)
	if err != nil {
		return "", err
	}
	return "0x" + strings.ToLower(hex.EncodeToString(sig)), nil
}

// UintStr converts decimal string to big.Int, returning 0 on failure.
func UintStr(s string) *big.Int {
	z := new(big.Int)
	if _, ok := z.SetString(s, 10); !ok {
		return big.NewInt(0)
	}
	return z
}

// Deadline returns a unix timestamp as big.Int for the provided offset.
func Deadline(after time.Duration) *big.Int {
	return big.NewInt(time.Now().Add(after).Unix())
}

// AddressZero returns the zero address for convenience.
func AddressZero() gethcommon.Address { return gethcommon.Address{} }
