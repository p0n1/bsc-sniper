// SPDX-License-Identifier: UNLICENSED
pragma solidity ^0.8.13;

import {IERC20} from "lib/forge-std/src/interfaces/IERC20.sol";

/// @notice Minimal WBNB/WETH interface
interface IWETH {
    function deposit() external payable;
    function withdraw(uint256) external;
    function transfer(address to, uint256 value) external returns (bool);
    function balanceOf(address) external view returns (uint256);
}

/// @notice Minimal PancakeSwap V2 router interface (compatible with UniswapV2)
interface IPancakeV2Router02 {
    function swapExactTokensForTokensSupportingFeeOnTransferTokens(
        uint256 amountIn,
        uint256 amountOutMin,
        address[] calldata path,
        address to,
        uint256 deadline
    ) external;
}

/// @notice Minimal PancakeSwap V3 router interface (compatible with UniswapV3)
interface IPancakeV3Router {
    struct ExactInputSingleParams {
        address tokenIn;
        address tokenOut;
        uint24 fee;
        address recipient;
        uint256 deadline;
        uint256 amountIn;
        uint256 amountOutMinimum;
        uint160 sqrtPriceLimitX96;
    }

    struct ExactInputParams {
        bytes path;
        address recipient;
        uint256 deadline;
        uint256 amountIn;
        uint256 amountOutMinimum;
    }

    function exactInputSingle(ExactInputSingleParams calldata params) external payable returns (uint256 amountOut);
    function exactInput(ExactInputParams calldata params) external payable returns (uint256 amountOut);
}

/// @notice Minimal PancakeSwap V3 QuoterV2 interface for on-chain quoting
interface IQuoterV2 {
    // Seems not same with Uniswap
    struct QuoteExactInputSingleParams {
        address tokenIn;
        address tokenOut;
        uint256 amountIn;
        uint24 fee;
        uint160 sqrtPriceLimitX96;
    }

    function quoteExactInputSingle(QuoteExactInputSingleParams calldata params)
        external
        returns (uint256 amountOut, uint160 sqrtPriceX96After, uint32 initializedTicksCrossed, uint256 gasEstimate);
}

/// @notice Minimal ownable to avoid external dependencies
abstract contract Ownable {
    address public owner;

    event OwnershipTransferred(address indexed previousOwner, address indexed newOwner);

    constructor(address initialOwner) {
        require(initialOwner != address(0), "OwnerZero");
        owner = initialOwner;
        emit OwnershipTransferred(address(0), initialOwner);
    }

    modifier onlyOwner() {
        require(msg.sender == owner, "NotOwner");
        _;
    }

    function transferOwnership(address newOwner) external onlyOwner {
        require(newOwner != address(0), "OwnerZero");
        emit OwnershipTransferred(owner, newOwner);
        owner = newOwner;
    }
}

/// @title SniperSwapExecutor
/// @notice Holds quote tokens, executes swaps on PancakeSwap V2/V3, and tips a builder in native BNB.
/// @dev Keep simple and explicit for maintainability.
contract SniperSwapExecutor is Ownable {
    // Immutable core addresses
    address public immutable WBNB;
    address public immutable PCS_V2_ROUTER;
    address public immutable PCS_V3_ROUTER;
    address public immutable QUOTER_V2;

    // Execution control
    mapping(address => bool) public isExecutor;

    // Events
    event ExecutorUpdated(address indexed executor, bool allowed);
    event V2SwapExecuted(address indexed caller, address[] path, uint256 amountIn, uint256 minOut, address recipient);
    event V3SwapExecuted(
        address indexed caller,
        address tokenIn,
        address tokenOut,
        uint24 fee,
        uint256 amountIn,
        uint256 minOut,
        address recipient
    );
    event V3PathSwapExecuted(address indexed caller, bytes path, uint256 amountIn, uint256 minOut, address recipient);
    event BuilderTipped(address indexed builder, uint256 amount);
    event Swept(address indexed token, address indexed to, uint256 amount);
    event SweptNative(address indexed to, uint256 amount);

    // Errors
    error NotAuthorized();

    constructor(address wbnb, address pcsV2Router, address pcsV3Router, address quoterV2, address initialOwner)
        Ownable(initialOwner)
    {
        require(
            wbnb != address(0) && pcsV2Router != address(0) && pcsV3Router != address(0) && quoterV2 != address(0),
            "ZeroAddr"
        );
        WBNB = wbnb;
        PCS_V2_ROUTER = pcsV2Router;
        PCS_V3_ROUTER = pcsV3Router;
        QUOTER_V2 = quoterV2;
    }

    // Receive native BNB (used when unwrapping WBNB for tips)
    receive() external payable {}

    // --- Admin ---
    function setExecutor(address executor, bool allowed) external onlyOwner {
        isExecutor[executor] = allowed;
        emit ExecutorUpdated(executor, allowed);
    }

    // --- Execution Control ---
    modifier onlyExecutor() {
        if (!(isExecutor[msg.sender] || msg.sender == owner)) revert NotAuthorized();
        _;
    }

    // --- Swap on PancakeSwap V2 ---
    struct V2SwapParams {
        address[] path; // [tokenIn, ..., tokenOut]
        uint256 amountIn;
        uint256 amountOutMin;
        address recipient; // where tokenOut should be sent
        uint256 deadline;
        address builder;
    }

    function executeV2SwapAndTip(V2SwapParams calldata p) external payable onlyExecutor {
        require(p.path.length >= 2, "BadPath");
        address tokenIn = p.path[0];

        // Approve exact amountIn for router (reset to zero first for safety)
        IERC20(tokenIn).approve(PCS_V2_ROUTER, 0);
        IERC20(tokenIn).approve(PCS_V2_ROUTER, p.amountIn);

        IPancakeV2Router02(PCS_V2_ROUTER).swapExactTokensForTokensSupportingFeeOnTransferTokens(
            p.amountIn, p.amountOutMin, p.path, p.recipient, p.deadline
        );

        emit V2SwapExecuted(msg.sender, p.path, p.amountIn, p.amountOutMin, p.recipient);

        _payTipNative(p.builder);
    }

    // --- Swap on PancakeSwap V3 (exactInputSingle) ---
    struct V3SingleParams {
        address tokenIn;
        address tokenOut;
        uint24 fee;
        uint256 amountIn;
        uint256 amountOutMin;
        uint160 sqrtPriceLimitX96;
        address recipient;
        uint256 deadline;
        address builder;
    }

    function executeV3ExactInputSingleAndTip(V3SingleParams calldata p)
        external
        payable
        onlyExecutor
        returns (uint256 amountOut)
    {
        // Approve exact amountIn for router (reset to zero first for safety)
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, 0);
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, p.amountIn);

        IPancakeV3Router.ExactInputSingleParams memory params = IPancakeV3Router.ExactInputSingleParams({
            tokenIn: p.tokenIn,
            tokenOut: p.tokenOut,
            fee: p.fee,
            recipient: p.recipient,
            deadline: p.deadline,
            amountIn: p.amountIn,
            amountOutMinimum: p.amountOutMin,
            sqrtPriceLimitX96: p.sqrtPriceLimitX96
        });

        amountOut = IPancakeV3Router(PCS_V3_ROUTER).exactInputSingle(params);

        emit V3SwapExecuted(msg.sender, p.tokenIn, p.tokenOut, p.fee, p.amountIn, p.amountOutMin, p.recipient);

        _payTipNative(p.builder);
    }

    // --- Auto-buy on PancakeSwap V3 under a target execution price ---
    struct V3AutoUnderPriceParams {
        address tokenIn;
        address tokenOut;
        uint24 fee;
        uint160 sqrtPriceLimitX96; // 0 for no limit
        address recipient;
        uint256 deadline;
        address builder;
        uint256 targetMaxInPerOutPriceX18; // price = amountInRaw * 1e18 / amountOutRaw, must be max acceptable
        uint256 maxIterations; // 0 -> default 12
        uint256 minTradeAmountWei; // Minimal trade floor. Prevents executing dust-sized swaps.
    }

    /// @notice Internal helper to binary search the maximum amountIn meeting the target price.
    /// @dev Uses on-chain QuoterV2 with the provided tokenIn balance as the upper bound.
    /// @return bestIn The maximum acceptable amountIn under the target price
    /// @return bestOut The quoted amountOut corresponding to bestIn
    function _findMaxBuyableUnderPrice(V3AutoUnderPriceParams calldata p, uint256 balanceIn)
        internal
        returns (uint256 bestIn, uint256 bestOut)
    {
        uint256 iterations = p.maxIterations == 0 ? 6 : p.maxIterations;
        uint256 low = 0;
        uint256 high = balanceIn;
        bestIn = 0;
        bestOut = 0;

        // Fast path: if the full balance satisfies the target price, use it directly
        if (balanceIn > 0) {
            IQuoterV2.QuoteExactInputSingleParams memory qFull = IQuoterV2.QuoteExactInputSingleParams({
                tokenIn: p.tokenIn,
                tokenOut: p.tokenOut,
                fee: p.fee,
                amountIn: balanceIn,
                sqrtPriceLimitX96: p.sqrtPriceLimitX96
            });

            (uint256 quotedFull,,,) = IQuoterV2(QUOTER_V2).quoteExactInputSingle(qFull);
            if (quotedFull > 0 && balanceIn * 1e18 <= p.targetMaxInPerOutPriceX18 * quotedFull) {
                return (balanceIn, quotedFull);
            } else {
                // Avoid re-quoting balanceIn within the binary search
                high = balanceIn - 1;
            }
        }

        for (uint256 i = 0; i < iterations && low < high; i++) {
            uint256 mid = (low + high + 1) / 2; // upper mid to ensure progress

            IQuoterV2.QuoteExactInputSingleParams memory q = IQuoterV2.QuoteExactInputSingleParams({
                tokenIn: p.tokenIn,
                tokenOut: p.tokenOut,
                fee: p.fee,
                amountIn: mid,
                sqrtPriceLimitX96: p.sqrtPriceLimitX96
            });

            (uint256 quotedOut,,,) = IQuoterV2(QUOTER_V2).quoteExactInputSingle(q);

            if (quotedOut > 0 && mid * 1e18 <= p.targetMaxInPerOutPriceX18 * quotedOut) {
                bestIn = mid;
                bestOut = quotedOut;
                low = mid;
            } else {
                if (mid == 0) break;
                high = mid - 1;
            }
        }
    }

    /// @notice Buys as much tokenOut as possible such that average execution price <= target price.
    /// @dev Uses on-chain QuoterV2 and the contract's full balance of tokenIn as budget.
    /// @return amountOut The actual amountOut received from router
    function executeV3BuyMaxUnderPriceAndTip(V3AutoUnderPriceParams calldata p)
        external
        payable
        onlyExecutor
        returns (uint256 amountOut)
    {
        require(p.tokenIn != address(0) && p.tokenOut != address(0), "ZeroAddr");
        require(p.recipient != address(0), "RecipientZero");
        require(p.targetMaxInPerOutPriceX18 > 0, "BadTarget");

        uint256 balanceIn = IERC20(p.tokenIn).balanceOf(address(this));
        require(balanceIn > p.minTradeAmountWei, "NoBalance");

        (uint256 bestIn, uint256 bestOut) = _findMaxBuyableUnderPrice(p, balanceIn);

        require(bestIn > 0 && bestIn <= balanceIn, "NoBuyableAmount");
        // Skip if the computed optimal trade is too small (dust), to avoid wasting gas.
        require(bestIn >= p.minTradeAmountWei, "TooSmall");

        // Compute minOut from target price to enforce execution price <= target
        uint256 minOutFromTarget = (bestIn * 1e18) / p.targetMaxInPerOutPriceX18;
        // Use the smaller of quoted and target-based minOut to reduce revert risk while preserving price constraint
        uint256 minOut = bestOut < minOutFromTarget ? bestOut : minOutFromTarget;
        require(minOut > 0, "MinOutZero");

        // Approve router for bestIn
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, 0);
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, bestIn);

        IPancakeV3Router.ExactInputSingleParams memory params = IPancakeV3Router.ExactInputSingleParams({
            tokenIn: p.tokenIn,
            tokenOut: p.tokenOut,
            fee: p.fee,
            recipient: p.recipient,
            deadline: p.deadline,
            amountIn: bestIn,
            amountOutMinimum: minOut,
            sqrtPriceLimitX96: p.sqrtPriceLimitX96
        });

        amountOut = IPancakeV3Router(PCS_V3_ROUTER).exactInputSingle(params);

        emit V3SwapExecuted(msg.sender, p.tokenIn, p.tokenOut, p.fee, bestIn, minOut, p.recipient);

        _payTipNative(p.builder);
    }

    // --- Swap on PancakeSwap V3 using a bytes path (multi-hop) ---
    struct V3PathParams {
        bytes path; // encoded as: tokenIn (20 bytes) | fee (3) | tokenMid/out (20) | fee (3) | tokenOut (20) ...
        address tokenIn; // for approval only
        uint256 amountIn;
        uint256 amountOutMin;
        address recipient;
        uint256 deadline;
        address builder;
    }

    function executeV3ExactInputPathAndTip(V3PathParams calldata p)
        external
        payable
        onlyExecutor
        returns (uint256 amountOut)
    {
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, 0);
        IERC20(p.tokenIn).approve(PCS_V3_ROUTER, p.amountIn);

        IPancakeV3Router.ExactInputParams memory params = IPancakeV3Router.ExactInputParams({
            path: p.path,
            recipient: p.recipient,
            deadline: p.deadline,
            amountIn: p.amountIn,
            amountOutMinimum: p.amountOutMin
        });

        amountOut = IPancakeV3Router(PCS_V3_ROUTER).exactInput(params);

        emit V3PathSwapExecuted(msg.sender, p.path, p.amountIn, p.amountOutMin, p.recipient);

        _payTipNative(p.builder);
    }

    // --- Tip helper ---
    function _payTipNative(address builder) internal {
        uint256 tipWei = msg.value;
        if (tipWei == 0) return;
        (bool ok,) = builder.call{value: tipWei}("");
        require(ok, "TipFail");
        emit BuilderTipped(builder, tipWei);
    }

    // --- Owner sweep functions ---
    function sweepToken(address token, address to, uint256 amount) external onlyOwner {
        require(IERC20(token).transfer(to, amount), "TransferFailed");
        emit Swept(token, to, amount);
    }

    function sweepNative(address to, uint256 amount) external onlyOwner {
        (bool ok,) = to.call{value: amount}("");
        require(ok, "NativeSendFail");
        emit SweptNative(to, amount);
    }
}
