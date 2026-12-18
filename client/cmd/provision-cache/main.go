package main

import (
	"fmt"
	"os"

	"exodus-client/internal/cache"
)

func main() {
	token := os.Getenv("EXODUS_TG_TOKEN")
	chatID := os.Getenv("EXODUS_TG_CHAT")
	path, err := cache.SaveTelegramCredentials(token, chatID)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Println("Wrote Telegram credentials cache:", path)
}
