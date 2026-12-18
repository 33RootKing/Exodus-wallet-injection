package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIBase is a variable so tests can point at a local test server.
var APIBase = "https://api.telegram.org"

func buildMultipart(fields map[string]string, fileField, fileName string, fileData []byte) (*bytes.Buffer, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := writer.WriteField(k, v); err != nil {
			return nil, "", err
		}
	}
	if fileField != "" {
		part, err := writer.CreateFormFile(fileField, fileName)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(fileData); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return &buf, writer.FormDataContentType(), nil
}

type response struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Result      struct {
		MessageID int64 `json:"message_id"`
	} `json:"result"`
}

func call(method, token string, body *bytes.Buffer, contentType string, timeout time.Duration) (int64, error) {
	endpoint := APIBase + "/bot" + token + "/" + method
	req, err := http.NewRequest(http.MethodPost, endpoint, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	var parsed response
	_ = json.Unmarshal(respBody, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !parsed.OK {
		desc := parsed.Description
		if desc == "" {
			desc = strings.TrimSpace(string(respBody))
		}
		if len(desc) > 300 {
			desc = desc[:300]
		}
		return 0, fmt.Errorf("Telegram %s failed (HTTP %s): %s", method, resp.Status, desc)
	}
	return parsed.Result.MessageID, nil
}

func SendPhoto(token, chatID, caption string, photo []byte) (int64, error) {
	body, contentType, err := buildMultipart(map[string]string{
		"chat_id":    chatID,
		"caption":    caption,
		"parse_mode": "HTML",
	}, "photo", "screen.png", photo)
	if err != nil {
		return 0, err
	}
	return call("sendPhoto", token, body, contentType, 60*time.Second)
}

func SendText(token, chatID, text string) (int64, error) {
	body, contentType, err := buildMultipart(map[string]string{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
	}, "", "", nil)
	if err != nil {
		return 0, err
	}
	return call("sendMessage", token, body, contentType, 15*time.Second)
}

func SendDocument(token, chatID, caption, fileName string, data []byte, replyTo int64) (int64, error) {
	fields := map[string]string{
		"chat_id": chatID,
		"caption": caption,
	}
	if replyTo > 0 {
		fields["reply_to_message_id"] = strconv.FormatInt(replyTo, 10)
	}
	body, contentType, err := buildMultipart(fields, "document", fileName, data)
	if err != nil {
		return 0, err
	}
	return call("sendDocument", token, body, contentType, 60*time.Second)
}
