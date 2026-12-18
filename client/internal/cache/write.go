package cache

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"

	"exodus-client/internal/fsutil"
)

var (
	tokenPattern = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]+$`)
	chatPattern  = regexp.MustCompile(`^-?\d+$`)
)

func SaveTelegramCredentials(token, chatID string) (string, error) {
	token = strings.TrimSpace(token)
	chatID = strings.TrimSpace(chatID)
	if !tokenPattern.MatchString(token) {
		return "", errors.New("invalid Telegram bot token format")
	}
	if !chatPattern.MatchString(chatID) {
		return "", errors.New("invalid Telegram chat id format")
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	content := "k=" + base64.StdEncoding.EncodeToString(xorBytes(key, []byte(cacheMask))) + "\n" +
		"bt=" + base64.StdEncoding.EncodeToString(xorBytes([]byte(token), key)) + "\n" +
		"cid=" + base64.StdEncoding.EncodeToString(xorBytes([]byte(chatID), key)) + "\n"
	path, err := Path()
	if err != nil {
		return "", err
	}
	if err := fsutil.EnsureParentDir(path); err != nil {
		return "", err
	}
	if err := fsutil.WriteBytesAtomic([]byte(content), path, 0600); err != nil {
		return "", err
	}
	return path, nil
}
