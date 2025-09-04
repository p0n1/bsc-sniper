package logging

import (
	"os"
	"strings"

	gethlog "github.com/ethereum/go-ethereum/log"
)

// Setup configures the global logger.
func Setup(level, format string) {
	lvl := gethlog.LevelInfo
	switch strings.ToLower(level) {
	case "trace":
		lvl = gethlog.LevelTrace
	case "debug":
		lvl = gethlog.LevelDebug
	case "warn", "warning":
		lvl = gethlog.LevelWarn
	case "error", "err":
		lvl = gethlog.LevelError
	case "crit":
		lvl = gethlog.LevelCrit
	}

	var handler = gethlog.LogfmtHandlerWithLevel(os.Stdout, lvl)
	if strings.ToLower(format) == "json" {
		handler = gethlog.JSONHandlerWithLevel(os.Stdout, lvl)
	}
	gethlog.SetDefault(gethlog.NewLogger(handler))
}
