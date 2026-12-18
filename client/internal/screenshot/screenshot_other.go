//go:build !windows

package screenshot

import "errors"

func CapturePNG() ([]byte, int, int, error) {
	return nil, 0, 0, errors.New("screen capture is only supported on Windows")
}
