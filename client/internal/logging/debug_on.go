//go:build exodusdebug

package logging

import (
	"fmt"
	"os"
)

const DebugEnabled = true

func SetupOutput() {}

func PrintLog(text string) {
	fmt.Println("----- install-log.txt -----")
	fmt.Print(text)
	fmt.Println("---------------------------")
}

func Printf(format string, args ...interface{}) {
	fmt.Printf(format, args...)
}

func Errf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format, args...)
}
