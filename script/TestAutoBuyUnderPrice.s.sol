// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "lib/forge-std/src/Script.sol";
import {console2 as console} from "lib/forge-std/src/console2.sol";
import {IERC20} from "lib/forge-std/src/interfaces/IERC20.sol";

import {SniperSwapExecutor, IWETH} from "../src/SniperSwapExecutor.sol";

/// @dev Tests executeV3BuyMaxUnderPriceAndTip by funding executor with WBNB and buying USDT under a target price
contract TestAutoBuyUnderPrice is Script {
    // BSC mainnet addresses
    address constant WBNB = 0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c;
    address constant USDT = 0x55d398326f99059fF775485246999027B3197955;

    // Typical fee tier for WBNB/USDT on Pancake v3 is 0.05% = 500
    uint24 constant V3_FEE = 500;

    // Budget to fund into the executor for this test (in WBNB wei)
    uint256 public budgetInWbnb = 0.001 ether;

    // Tip amount in native BNB
    uint256 public tipAmount = 0.00001 ether;

    function run() external {
        uint256 pk = vm.envUint("PRIVATE_KEY");
        address caller = vm.addr(pk);
        address payable executor = payable(vm.envAddress("EXECUTOR_ADDRESS"));

        console.log("Caller:", caller);
        console.log("Executor:", executor);

        vm.startBroadcast(pk);

        // Ensure the executor has WBNB budget to spend
        if (budgetInWbnb > 0) {
            IWETH(WBNB).deposit{value: budgetInWbnb}();
            require(IERC20(WBNB).transfer(executor, budgetInWbnb), "fund exec WBNB fail");
            console.log("Funded executor with WBNB:", budgetInWbnb);
        }

        // // Set a generous max acceptable execution price (WBNB per USDT scaled by 1e18)
        // // For example, 0.00118 WBNB per 1 USDT (i.e., ~1/850). Adjust as needed.
        // uint256 targetMaxInPerOutPriceX18 = 118e13; // 0.00118 * 1e18 -> 118/1e5 * 1e18

        // SniperSwapExecutor.V3AutoUnderPriceParams memory p;
        // p.tokenIn = WBNB;
        // p.tokenOut = USDT;
        // p.fee = V3_FEE;
        // p.sqrtPriceLimitX96 = 0;
        // p.recipient = caller;
        // p.deadline = block.timestamp + 300;
        // p.builder = caller; // tip ourselves for test
        // p.targetMaxInPerOutPriceX18 = targetMaxInPerOutPriceX18;
        // p.maxIterations = 0; // use default in contract

        // uint256 amountOut = SniperSwapExecutor(executor).executeV3BuyMaxUnderPriceAndTip{value: tipAmount}(p);
        // console.log("Auto buy under price executed. AmountOut:", amountOut);

        vm.stopBroadcast();
    }

    receive() external payable {}
}


