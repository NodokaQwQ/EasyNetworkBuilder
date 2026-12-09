package main

import (
	"log/slog"
	"os"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/cmd"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils"
	logger "github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/utils/log"
)

func main() {
	// Version probes are consumed by the updater and must contain no log prefix.
	if len(os.Args) > 1 && os.Args[1] == "version" {
		cmd.Execute()
		return
	}
	if utils.VersionHash == "unknown" {
		logger.Setup(slog.LevelDebug)
	} else {
		logger.Setup(slog.LevelInfo)
	}

	logger.Infof("server", "ENB Head %s (%s)", utils.CurrentVersion, utils.VersionHash)

	cmd.Execute()
}
