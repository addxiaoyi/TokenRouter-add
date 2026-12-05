package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// delivery.go coordinates scheduled and manual sends across the supported
// channels. It persists an attempt before catalog access or remote requests, so
// process restarts preserve the interval even when a provider accepted an image
// but its response was lost. These boundaries preserve restart timing and avoid
// duplicate images after an uncertain provider result.
//
// Provider message identifiers differ in representation; the stored identifier
// accepts Telegram's legacy numeric value and QQ's string. A saved receipt is
// written only after the provider confirms delivery, and a receipt-write failure
// never triggers another remote send. The caller receives the confirmed receipt
// with a distinct storage error, keeping platform acceptance separate from local
// history persistence. Work and final persistence have separate bounded budgets.

const (
	// These budgets reserve time within the host's sixty-second route and task limits for final receipt persistence.
	sendWorkTimeout     = 50 * time.Second
	deliverySaveTimeout = 5 * time.Second
)

// delivery records the shared attempt clock and last confirmed provider receipt.
type delivery struct {
	AttemptedAt time.Time         `json:"attempted_at"` // latest admitted send attempt
	SentAt      time.Time         `json:"sent_at"`      // latest confirmed image timestamp
	MessageID   messageIdentifier `json:"message_id"`   // latest confirmed provider message
	Channel     string            `json:"channel"`      // provider of the confirmed message
	Destination string            `json:"chat_id"`      // last confirmed destination; the key preserves older records
	Error       string            `json:"error"`        // safe latest attempt diagnostic
}

// messageIdentifier keeps provider message IDs as text while accepting old Telegram KV numbers.
type messageIdentifier string

// receiptSaveError identifies confirmed delivery whose final history write failed.
type receiptSaveError struct {
	cause error // underlying host storage failure
}

// channelError carries a provider diagnostic that contains no credential or raw response text.
type channelError struct {
	message string // safe administrator facing text
}

// UnmarshalJSON preserves QQ string IDs and accepts integer Telegram IDs written by earlier KV records.
// It decodes strings directly; other values must be base-10 integers within
// int64, so floats, nulls, and unrelated types cannot be mistaken for receipts.
// Existing delivery history therefore loads after identifiers become
// cross-platform text, while invalid persisted data still stops scheduling with
// a visible state error.
func (identifier *messageIdentifier) UnmarshalJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("decode message identifier: null is invalid")
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		*identifier = messageIdentifier(text)
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var number json.Number
	if err := decoder.Decode(&number); err != nil {
		return fmt.Errorf("decode message identifier: %w", err)
	}
	value, err := strconv.ParseInt(number.String(), 10, 64)
	if err != nil {
		return fmt.Errorf("decode legacy message identifier: %w", err)
	}
	*identifier = messageIdentifier(strconv.FormatInt(value, 10))
	return nil
}

// readDelivery loads send timing and the last confirmed message receipt.
// Missing records represent the initial state; storage and invalid-record errors
// propagate so scheduling does not mistake unavailable state for a fresh interval.
func (app *reporter) readDelivery(ctx context.Context) (delivery, error) {
	stored, err := app.env.Host.KV.Get(ctx, stateCollection, "delivery")
	if err != nil {
		return delivery{}, err
	}
	if !stored.Found {
		return delivery{}, nil
	}
	var value delivery
	err = json.Unmarshal(stored.ValueJson, &value)
	return value, err
}

// send records one admitted attempt, refreshes the public catalog, and dispatches one image.
// Callers hold the shared reporter lock. The attempt is persisted before external work,
// and the configured interval covers both confirmed and uncertain outcomes. A fresh
// catalog is required for delivery; the saved preview remains available only to preview
// routes. Provider receipts are persisted separately, so a KV failure after successful
// delivery returns receiptSaveError alongside the confirmed receipt. External work
// shares a fifty-second budget; final persistence gets five seconds even when the
// caller disconnects after the provider has accepted the image.
func (app *reporter) send(ctx context.Context, settings settings, previous delivery) (delivery, error) {
	if !settings.CredentialConfigured || settings.Destination == "" {
		return previous, fmt.Errorf("请先补全当前渠道的凭据和目标")
	}
	work, cancel := context.WithTimeout(ctx, sendWorkTimeout)
	defer cancel()
	previous.AttemptedAt = time.Now()
	previous.Error = ""
	if _, err := app.env.Host.KV.Put(work, stateCollection, "delivery", previous); err != nil {
		return previous, fmt.Errorf("save broadcast attempt: %w", err)
	}
	report, err := app.refresh(work)
	if err == nil {
		var picture []byte
		picture, err = renderPNG(report, settings.Title, settings.Location, false)
		if err == nil {
			var messageID string
			messageID, err = sendChannel(work, settings, picture, report.CollectedAt)
			if err == nil {
				previous.SentAt = time.Now()
				previous.MessageID = messageIdentifier(messageID)
				previous.Channel = settings.Channel
				previous.Destination = settings.Destination
			}
		}
	}
	if err != nil {
		previous.Error = safeSendError(err)
	}
	// Preserve confirmed or uncertain outcomes after browser cancellation; the saved attempt already prevents immediate scheduled redelivery.
	save, finish := context.WithTimeout(context.WithoutCancel(ctx), deliverySaveTimeout)
	defer finish()
	if _, persistErr := app.env.Host.KV.Put(save, stateCollection, "delivery", previous); persistErr != nil {
		if err == nil {
			return previous, &receiptSaveError{cause: persistErr}
		}
		return previous, errors.Join(err, fmt.Errorf("save broadcast outcome: %w", persistErr))
	}
	return previous, err
}

// sendChannel selects the configured provider and returns its confirmed message identifier.
func sendChannel(ctx context.Context, settings settings, picture []byte, collected time.Time) (string, error) {
	switch settings.Channel {
	case "telegram":
		return sendPhoto(ctx, settings, picture, collected)
	case "qq":
		return sendQQImage(ctx, settings, picture)
	default:
		return "", fmt.Errorf("unsupported broadcast channel %q", settings.Channel)
	}
}

// safeSendError keeps credentials and internal host details out of stored and browser-visible diagnostics.
func safeSendError(err error) string {
	var saveFailure *receiptSaveError
	if errors.As(err, &saveFailure) {
		return "图片已发送，发送记录保存失败。请保留消息编号并检查目标群或频道。"
	}
	var failure *channelError
	if errors.As(err, &failure) {
		return failure.message
	}
	return "播报未完成，请检查公开目录和插件运行日志"
}

// Error returns the provider-safe diagnostic selected for administrators and logs.
func (failure *channelError) Error() string {
	return failure.message
}

// Error preserves the storage cause for logs after confirmed provider delivery.
func (failure *receiptSaveError) Error() string {
	return fmt.Sprintf("image sent; save broadcast receipt: %v", failure.cause)
}

// Unwrap exposes the host storage failure for internal error inspection.
func (failure *receiptSaveError) Unwrap() error {
	return failure.cause
}
