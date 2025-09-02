// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "lib/forge-std/src/Script.sol";
import {console2 as console} from "lib/forge-std/src/console2.sol";
import {IERC20} from "lib/forge-std/src/interfaces/IERC20.sol";

import {SniperSwapExecutor} from "../src/SniperSwapExecutor.sol";

/// @dev Sweep tokens and native BNB from the deployed SniperSwapExecutor back to the owner or specified recipient
contract SweepSniperExecutor is Script {
    function run() external {
        uint256 pk = vm.envUint("PRIVATE_KEY");
        address payable executor = payable(vm.envAddress("EXECUTOR_ADDRESS"));
        address recipient = vm.envAddress("RECIPIENT_ADDRESS"); // can be owner wallet

        vm.startBroadcast(pk);

        // Sweep native (if any)
        uint256 nativeBal = executor.balance;
        if (nativeBal > 0) {
            SniperSwapExecutor(executor).sweepNative(recipient, nativeBal);
            console.log("Swept native BNB:", nativeBal);
        }

        // Optionally sweep specific tokens via env list (comma-separated)
        string memory tokenList = vm.envOr("SWEEP_TOKENS", string(""));
        if (bytes(tokenList).length > 0) {
            // Parse comma-separated list of addresses
            string[] memory parts = vm.split(tokenList, ",");
            for (uint256 i = 0; i < parts.length; i++) {
                address token = vm.parseAddress(parts[i]);
                uint256 bal = IERC20(token).balanceOf(executor);
                if (bal > 0) {
                    SniperSwapExecutor(executor).sweepToken(token, recipient, bal);
                    console.log("Swept token:", token, "amount:", bal);
                }
            }
        }

        vm.stopBroadcast();
    }
}


