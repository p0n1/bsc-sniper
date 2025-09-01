package detector

import (
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func computeMethodID(signature string) [4]byte {
	var id [4]byte
	full := crypto.Keccak256([]byte(signature))
	copy(id[:], full[:4])
	return id
}

func computeEventTopic(signature string) common.Hash {
	return common.BytesToHash(crypto.Keccak256([]byte(signature)))
}

func parseAddressesCSV(csv string) map[common.Address]struct{} {
	result := make(map[common.Address]struct{})
	for _, p := range strings.Split(csv, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		result[common.HexToAddress(p)] = struct{}{}
	}
	return result
}

func containsAddress(set map[common.Address]struct{}, addr common.Address) bool {
	if len(set) == 0 {
		return true
	}
	_, ok := set[addr]
	return ok
}
