// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {Script} from "lib/forge-std/src/Script.sol";
import {console2 as console} from "lib/forge-std/src/console2.sol";
import {IERC20} from "lib/forge-std/src/interfaces/IERC20.sol";

import {SniperSwapExecutor, IWETH} from "../src/SniperSwapExecutor.sol";

/// @dev Deploys SniperSwapExecutor on BSC mainnet and optionally funds it with WBNB
contract DeploySniperSwapExecutor is Script {
    // BSC mainnet addresses
    address constant WBNB = 0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c;
    address constant PCS_V2_ROUTER = 0x10ED43C718714eb63d5aA57B78B54704E256024E;
    address constant PCS_V3_ROUTER = 0x1b81D678ffb9C0263b24A97847620C99d213eB14;
    // Pancake v3 QuoterV2 (BSC mainnet). Update if different for your environment.
    address constant QUOTER_V2 = 0xB048Bbc1Ee6b733FFfCFb9e9CeF7375518e25997;

    // Optional initial WBNB funding amount (wei). Adjust before running if desired.
    uint256 public initialWbnbAmountWei = 0.01 ether;

    function run() external {
        uint256 pk = vm.envUint("PRIVATE_KEY");
        address deployer = vm.addr(pk);

        console.log("Deployer:", deployer);

        vm.startBroadcast(pk);

        SniperSwapExecutor exec = new SniperSwapExecutor(WBNB, PCS_V2_ROUTER, PCS_V3_ROUTER, QUOTER_V2, deployer);
        console.log("SniperSwapExecutor deployed at:", address(exec));

        // allow deployer as executor
        exec.setExecutor(deployer, true);

        // Optionally fund contract with WBNB for test swaps
        if (initialWbnbAmountWei > 0) {
            // Wrap native BNB to WBNB
            IWETH(WBNB).deposit{value: initialWbnbAmountWei}();
            // Transfer WBNB to the executor contract
            require(IERC20(WBNB).transfer(address(exec), initialWbnbAmountWei), "fund transfer failed");
            console.log("Funded executor with WBNB:", initialWbnbAmountWei);
        }

        vm.stopBroadcast();
    }

    // Allow receiving native for wrapping during the script
    receive() external payable {}
}


