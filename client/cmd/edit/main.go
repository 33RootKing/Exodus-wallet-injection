package main

import (
	"fmt"
	"os"
	"strings"

	"exodus-client/internal/app"
	"exodus-client/internal/logging"
)

// Set at build time with -ldflags.
var remoteAsarURL = ""

const usageText = "usage: built.exe [--restore]\n"

func parseArgs(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	if len(args) == 1 && args[0] == "--restore" {
		return true, nil
	}
	return false, fmt.Errorf("%sunknown argument(s): %s", usageText, strings.Join(args, " "))
}

func main() {
	logging.SetupOutput()
	restore, err := parseArgs(os.Args[1:])
	if err != nil {
		if logging.DebugEnabled {
			logging.Errf("error: %v\n", err)
		}
		os.Exit(2)
	}
	if err := app.Run(restore, remoteAsarURL); err != nil {
		if logging.DebugEnabled {
			logging.Errf("error: %v\n", err)
		}
		os.Exit(1)
	}
}
