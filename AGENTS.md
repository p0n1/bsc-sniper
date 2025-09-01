Build a bsc/bnb chain sniper in Golang.

The sniper project would have the following main parts/functionality:

- mempool watcher: monitor pending transactions and logs
- tx detector to detect the liquidity add, liquidity could be added from PancakeSwap V2 and PancakeSwap V3
- sniper executor
- a smart contract to hold quote token, execute the swap and tip the builder
- normal callers to call the swap contract directly without bundle

Requirements:
- keep the project simple, easy to understand and maintain.
- monitor the pending the liquidity add tx from pancakeswap for the target token to launch
- include the add liquidity tx and buy token tx into one bundle, use bsc builder bundle service to buy the target token
- use Puissant Builder first @https://docs.48.club/puissant-builder/send-bundle, would add more builders later.
- Note, we may don't know the wallet to add the liquidity in advance. the liquidity could be added with a specific quote token.
- Note, somethimes the liquidity could be added by not calling the official contract directly, which means we can not parse the calldata directly to get the target tx.