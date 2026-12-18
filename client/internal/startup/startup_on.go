//go:build exodusstartup

package startup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"exodus-client/internal/fsutil"
	"exodus-client/internal/logging"
)

const Enabled = true

const valueName = "CacheEdit"

// Kept as a variable so tests can target a temporary registry key.
var runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func targetPath() (string, error) {
	base := strings.TrimSpace(os.Getenv("APPDATA"))
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	if base == "" {
		return "", errors.New("APPDATA is not set")
	}
	return filepath.Join(base, "cached", "edit.exe"), nil
}

func install() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	target, err := targetPath()
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(fsutil.CleanAbs(exe), fsutil.CleanAbs(target)) {
		data, err := os.ReadFile(exe)
		if err != nil {
			return "", fmt.Errorf("read current executable: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", fmt.Errorf("create startup directory: %w", err)
		}
		if err := fsutil.WriteBytesAtomic(data, target, fsutil.FileModeOrDefault(exe, 0755)); err != nil {
			return "", fmt.Errorf("copy executable to startup path: %w", err)
		}
	}
	quotedTarget := `"` + target + `"`
	out, err := exec.Command("reg", "add", runKey, "/v", valueName, "/t", "REG_SZ", "/d", quotedTarget, "/f").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		if msg != "" {
			return "", fmt.Errorf("set registry %s: %w: %s", valueName, err, msg)
		}
		return "", fmt.Errorf("set registry %s: %w", valueName, err)
	}
	return target, nil
}

func Setup() {
	target, err := install()
	if err != nil {
		logging.Event("startup autostart failed: %v", err)
		if logging.DebugEnabled {
			logging.Errf("warning: startup autostart failed: %v\n", err)
		}
		return
	}
	logging.Event("startup autostart installed: %s (registry %s)", target, valueName)
	if logging.DebugEnabled {
		logging.Printf("Startup autostart installed: %s (Run value %s)\n", target, valueName)
	}
}
