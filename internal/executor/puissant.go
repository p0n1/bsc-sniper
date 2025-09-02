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

// PuissantClient is a minimal Puissant Builder JSON-RPC client for eth_sendBundle.
type PuissantClient struct {
	endpoint   string
	httpClient *http.Client
}

// NewPuissantClient creates a new PuissantClient with sensible defaults.
func NewPuissantClient(endpoint string) *PuissantClient {
	return &PuissantClient{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Name implements Sender.
func (c *PuissantClient) Name() string { return "puissant" }

type sendBundleParams struct {
	Txs               []string `json:"txs"`
	BackrunTarget     string   `json:"backrunTarget,omitempty"`
	MaxBlockNumber    *uint64  `json:"maxBlockNumber,omitempty"`
	MaxTimestamp      *uint64  `json:"maxTimestamp,omitempty"`
	RevertingTxHashes []string `json:"revertingTxHashes,omitempty"`
	NoMerge           *bool    `json:"noMerge,omitempty"`
	Sign48sp          string   `json:"48spSign,omitempty"`
}

type rpcRequest struct {
	JSONRPC string             `json:"jsonrpc"`
	ID      string             `json:"id"`
	Method  string             `json:"method"`
	Params  []sendBundleParams `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      string    `json:"id"`
	Result  string    `json:"result"`
	Error   *rpcError `json:"error"`
}

// SendBundle submits raw signed transactions as a bundle and returns the bundle hash.
func (c *PuissantClient) SendBundle(ctx context.Context, txs []string, opts ...Option) (string, error) {
	cfg := &Options{}
	for _, o := range opts {
		o(cfg)
	}

	payload := rpcRequest{
		JSONRPC: "2.0",
		ID:      "1",
		Method:  "eth_sendBundle",
		Params: []sendBundleParams{{
			Txs:               txs,
			BackrunTarget:     cfg.BackrunTarget,
			MaxBlockNumber:    cfg.MaxBlockNumber,
			MaxTimestamp:      cfg.MaxTimestamp,
			RevertingTxHashes: cfg.RevertingTxHashes,
			NoMerge:           cfg.NoMerge,
			Sign48sp:          cfg.Sign48sp,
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

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var decoded rpcResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return "", fmt.Errorf("decode response: %w; body=%s", err, string(respBody))
	}

	if decoded.Error != nil {
		return "", fmt.Errorf("rpc error %d: %s", decoded.Error.Code, decoded.Error.Message)
	}

	return decoded.Result, nil
}

// Options optional parameters for SendBundle.
type Options struct {
	BackrunTarget     string
	MaxBlockNumber    *uint64
	MaxTimestamp      *uint64
	RevertingTxHashes []string
	NoMerge           *bool
	Sign48sp          string
}

// Option applies an option to Options.
type Option func(*Options)

func WithBackrunTarget(hash string) Option { return func(o *Options) { o.BackrunTarget = hash } }
func WithMaxBlockNumber(n uint64) Option   { return func(o *Options) { o.MaxBlockNumber = &n } }
func WithMaxTimestamp(ts uint64) Option    { return func(o *Options) { o.MaxTimestamp = &ts } }
func WithRevertingTxHashes(h []string) Option {
	return func(o *Options) { o.RevertingTxHashes = append([]string{}, h...) }
}
func WithNoMerge(no bool) Option            { return func(o *Options) { o.NoMerge = &no } }
func With48SoulPointSign(sig string) Option { return func(o *Options) { o.Sign48sp = sig } }


