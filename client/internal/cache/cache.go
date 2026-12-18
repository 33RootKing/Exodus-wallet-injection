package cache

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const cacheMask = "MetaD-Exodus-Cache-v1"

func Path() (string, error) {
	base := strings.TrimSpace(os.Getenv("APPDATA"))
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "MetaD", "main.cache"), nil
}

func xorBytes(data, key []byte) []byte {
	out := make([]byte, len(data))
	for i := range data {
		out[i] = data[i] ^ key[i%len(key)]
	}
	return out
}

func LoadTelegramCredentials() (string, string, error) {
	cachePath, err := Path()
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return "", "", fmt.Errorf("Telegram cache not found at %s: %w", cachePath, err)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		idx := strings.IndexByte(line, '=')
		if idx > 0 {
			fields[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
	if fields["k"] == "" || fields["bt"] == "" || fields["cid"] == "" {
		return "", "", errors.New("invalid Telegram cache at " + cachePath)
	}
	wrapped, err := base64.StdEncoding.DecodeString(fields["k"])
	if err != nil {
		return "", "", fmt.Errorf("decode Telegram cache key: %w", err)
	}
	key := xorBytes(wrapped, []byte(cacheMask))
	if len(key) == 0 {
		return "", "", errors.New("invalid Telegram cache key")
	}
	decodeField := func(name string) (string, error) {
		raw, err := base64.StdEncoding.DecodeString(fields[name])
		if err != nil {
			return "", fmt.Errorf("decode Telegram cache %s: %w", name, err)
		}
		return string(xorBytes(raw, key)), nil
	}
	token, err := decodeField("bt")
	if err != nil {
		return "", "", err
	}
	chatID, err := decodeField("cid")
	if err != nil {
		return "", "", err
	}
	if token == "" || chatID == "" {
		return "", "", errors.New("empty Telegram credentials in cache")
	}
	return token, chatID, nil
}
