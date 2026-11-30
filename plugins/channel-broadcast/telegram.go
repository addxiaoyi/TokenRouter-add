package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// telegram.go sends one rendered PNG through Telegram's fixed Bot API origin.
// The transport posts a single photo and leaves bot polling to existing Telegram
// integrations. It builds on the shared delivery record in delivery.go, while
// secret-bearing URLs remain confined to the request and controlled errors keep
// tokens out of storage, logs, and administrator responses.

const (
	// These limits bound receipt decoding and keep enough time for persisted send outcomes.
	telegramResponseLimit  = 64 * 1024
	telegramRequestTimeout = 35 * time.Second
)

// sendPhoto sends a single multipart PNG through the fixed Telegram API origin.
// It honors cancellation and a transport deadline, follows no redirects, and
// never returns the secret-bearing request URL. Transport and malformed-response
// failures report uncertain delivery. Telegram rejection codes are surfaced without
// server text, and the caller must inspect the destination before retrying an
// uncertain request. This function performs neither polling nor automatic retries.
func sendPhoto(ctx context.Context, settings settings, picture []byte, collected time.Time) (string, error) {
	var payload bytes.Buffer
	form := multipart.NewWriter(&payload)
	if err := form.WriteField("chat_id", settings.TelegramChatID); err != nil {
		return "", err
	}
	caption := boundedText(settings.Title, 40) + " · 公开渠道状态\n目录采集 " + collected.In(settings.Location).Format("2006-01-02 15:04:05 MST")
	if err := form.WriteField("caption", caption); err != nil {
		return "", err
	}
	photo, err := form.CreateFormFile("photo", "channels.png")
	if err != nil {
		return "", err
	}
	if _, err := photo.Write(picture); err != nil {
		return "", err
	}
	if err := form.Close(); err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+settings.TelegramToken+"/sendPhoto", &payload)
	if err != nil {
		return "", &channelError{message: "Telegram 配置无效，请检查 Bot Token"}
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	client := &http.Client{
		Timeout:       telegramRequestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	reply, err := client.Do(request)
	if err != nil {
		return "", &channelError{message: "Telegram 发送结果未知，请先查看目标频道再重试"}
	}
	defer reply.Body.Close()
	var receipt struct {
		OK     bool `json:"ok"`         // Telegram application success flag
		Code   int  `json:"error_code"` // Telegram application error code
		Result struct {
			MessageID int64 `json:"message_id"` // confirmed destination message identifier
		} `json:"result"` // confirmed Telegram response receipt
	}
	if err := json.NewDecoder(io.LimitReader(reply.Body, telegramResponseLimit)).Decode(&receipt); err != nil {
		return "", &channelError{message: "Telegram 响应无法确认，请先查看目标频道再重试"}
	}
	if reply.StatusCode != http.StatusOK || !receipt.OK {
		return "", &channelError{message: fmt.Sprintf("Telegram 拒绝发送（HTTP %d，错误码 %d），请检查权限、目标和发送频率", reply.StatusCode, receipt.Code)}
	}
	if receipt.Result.MessageID <= 0 {
		return "", &channelError{message: "Telegram 未返回消息编号，请先查看目标频道再重试"}
	}
	return fmt.Sprint(receipt.Result.MessageID), nil
}
