package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// BlockRazorClient is a minimal BlockRazor Builder JSON-RPC client for eth_sendBundle.
type BlockRazorClient struct {
	endpoint   string
	apiToken   string
	httpClient *http.Client
}

// NewBlockRazorClient creates a new BlockRazor client. If apiToken is non-empty,
// it will be sent as an Authorization header for advanced features.
func NewBlockRazorClient(endpoint, apiToken string) *BlockRazorClient {
	return &BlockRazorClient{
		endpoint: endpoint,
		apiToken: apiToken,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Name implements Sender.
func (c *BlockRazorClient) Name() string { return "blockrazor" }

type brSendBundleParams struct {
	Txs               []string `json:"txs"`
	MaxBlockNumber    *uint64  `json:"maxBlockNumber,omitempty"`
	MinTimestamp      *uint64  `json:"minTimestamp,omitempty"`
	MaxTimestamp      *uint64  `json:"maxTimestamp,omitempty"`
	RevertingTxHashes []string `json:"revertingTxHashes,omitempty"`
	NoMerge           *bool    `json:"noMerge,omitempty"`
}

type brRPCRequest struct {
	JSONRPC string               `json:"jsonrpc"`
	ID      string               `json:"id"`
	Method  string               `json:"method"`
	Params  []brSendBundleParams `json:"params"`
}

type brRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type brRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      string      `json:"id"`
	Result  string      `json:"result"`
	Error   *brRPCError `json:"error"`
}

// SendBundle submits raw signed transactions as a bundle and returns the bundle hash.
func (c *BlockRazorClient) SendBundle(ctx context.Context, txs []string, opts ...Option) (string, error) {
	cfg := &Options{}
	for _, o := range opts {
		o(cfg)
	}

	payload := brRPCRequest{
		JSONRPC: "2.0",
		ID:      "1",
		Method:  "eth_sendBundle",
		Params: []brSendBundleParams{{
			Txs:               txs,
			MaxBlockNumber:    cfg.MaxBlockNumber,
			MaxTimestamp:      cfg.MaxTimestamp,
			RevertingTxHashes: cfg.RevertingTxHashes,
			NoMerge:           cfg.NoMerge,
		}},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiToken != "" {
		req.Header.Set("authorization", c.apiToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var decoded brRPCResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return "", fmt.Errorf("decode response: %w; body=%s", err, string(respBody))
	}

	if decoded.Error != nil {
		return "", fmt.Errorf("rpc error %d: %s", decoded.Error.Code, decoded.Error.Message)
	}

	return decoded.Result, nil
}
