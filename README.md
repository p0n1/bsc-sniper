Minimal BSC mempool monitor (pending txs + logs)
================================================

This is a tiny starter that connects to a BSC/BSC-compatible node by WebSocket and:

- subscribes to pending transaction hashes
- subscribes to logs (node may include pending and/or mined logs)

Requirements
------------

- Go 1.21+
- A BSC node with WebSocket enabled (e.g., `wss://...`)

Install deps
------------

```
go mod tidy
```

Run
---

```
WS_URL=wss://your-bsc-node/ws go run ./cmd/mempool -ws wss://your-bsc-node/ws
```

Flags/Env
---------

- `WS_URL` or `-ws`: WebSocket endpoint.

Notes
-----

- Pending logs availability depends on the node. Some providers may only deliver mined logs.
- For production, narrow the `FilterQuery` to PancakeSwap V2/V3 factory/router addresses and topics.

