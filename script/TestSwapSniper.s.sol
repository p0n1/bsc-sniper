// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "lib/forge-std/src/Script.sol";
import {console2 as console} from "lib/forge-std/src/console2.sol";
import {IERC20} from "lib/forge-std/src/interfaces/IERC20.sol";

import {SniperSwapExecutor, IWETH} from "../src/SniperSwapExecutor.sol";

/// @dev Executes a V2 and V3 test swap WBNB -> USDT using deployed SniperSwapExecutor on BSC mainnet
contract TestSwapSniper is Script {
    // BSC mainnet addresses
    address constant WBNB = 0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c;
    address constant USDT = 0x55d398326f99059fF775485246999027B3197955;

    // For V3, typical fee tier for WBNB/USDT on Pancake v3 is 0.05% = 500
    uint24 constant V3_FEE = 500;

    // Amount to swap in tests
    uint256 public amountIn = 0.00001 ether;

    // Tip amount in BNB
    uint256 public tipAmount = 0.00001 ether;

    function run() external {
        uint256 pk = vm.envUint("PRIVATE_KEY");
        address caller = vm.addr(pk);
        address payable executor = payable(vm.envAddress("EXECUTOR_ADDRESS"));

        console.log("Caller:", caller);
        console.log("Executor:", executor);

        vm.startBroadcast(pk);

        // Approve executor to pull WBNB if needed, but our contract expects tokens already in executor.
        // For this test, we transfer WBNB from caller to executor and have executor perform swaps to caller.
        // Ensure caller has WBNB; if only native BNB, wrap first.
        // IWETH(WBNB).deposit{value: amountIn}();
        // require(IERC20(WBNB).transfer(executor, amountIn), "fund exec WBNB fail");

        // V2 swap WBNB -> USDT to the caller; tip builder with small native
        SniperSwapExecutor.V2SwapParams memory v2p;
        v2p.path = new address[](2);
        v2p.path[0] = WBNB;
        v2p.path[1] = USDT;
        v2p.amountIn = amountIn;
        v2p.amountOutMin = 0; // for test only; in prod use slippage control
        v2p.recipient = caller;
        v2p.deadline = block.timestamp + 300;
        v2p.builder = caller; // tip ourselves for test
        SniperSwapExecutor(executor).executeV2SwapAndTip{value: tipAmount}(v2p);

        console.log("V2 swap executed");

        // Fund again for V3 single swap
        // IWETH(WBNB).deposit{value: amountIn}();
        // require(IERC20(WBNB).transfer(executor, amountIn), "fund exec WBNB fail v3");

        SniperSwapExecutor.V3SingleParams memory v3p;
        v3p.tokenIn = WBNB;
        v3p.tokenOut = USDT;
        v3p.fee = V3_FEE;
        v3p.amountIn = amountIn;
        v3p.amountOutMin = 0; // for test only
        v3p.sqrtPriceLimitX96 = 0;
        v3p.recipient = caller;
        v3p.deadline = block.timestamp + 300;
        v3p.builder = caller;
        SniperSwapExecutor(executor).executeV3ExactInputSingleAndTip{value: tipAmount}(v3p);

        console.log("V3 single swap executed");

        vm.stopBroadcast();
    }

    receive() external payable {}
}


