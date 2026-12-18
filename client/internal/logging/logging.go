package logging

import (
	"fmt"
	"strings"
	"time"
)

var installLogLines []string

func Event(format string, args ...interface{}) {
	line := "[" + time.Now().Format(time.RFC3339) + "] " + fmt.Sprintf(format, args...)
	installLogLines = append(installLogLines, line)
}

func Text() string {
	return strings.Join(installLogLines, "\n") + "\n"
}

func Reset() {
	installLogLines = nil
}
