//go:build !exodusdebug

package logging

import "os"

const DebugEnabled = false

func SetupOutput() {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err == nil {
		os.Stdout = devNull
		os.Stderr = devNull
	}
}

func PrintLog(text string) {}

func Printf(format string, args ...interface{}) {}

func Errf(format string, args ...interface{}) {}
