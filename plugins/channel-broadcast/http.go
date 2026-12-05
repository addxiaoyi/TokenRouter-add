package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/TokenFlux/TokenRouter/plugin-sdk/go/sdk"
)

// http.go exposes administrator previews and explicit channel delivery actions.
// Every route checks the host-supplied role in addition to manifest authorization.
// A shared admission lock prevents overlapping preview and send operations from
// building or posting repeated reports. Busy requests return a conflict that the
// management page presents as an actionable error.
//
// Preview refresh errors retain the previous successful report and mark its image
// as historical data. Initial failures return an unavailable response rather than
// an invented chart. Settings are edited through the host's native configuration
// form, so this API reports only credential presence, channel, and destination.
// Secret values and raw host errors never enter management responses.

const (
	// maxSendBodyBytes caps confirmation JSON before parsing or delivery state changes can occur.
	maxSendBodyBytes = 512
)

// pageStatus supplies safe configuration, delivery history, and the current PNG preview.
type pageStatus struct {
	Title                string          `json:"title"`                 // configured report heading
	Enabled              bool            `json:"enabled"`               // scheduled sending configuration
	IntervalMinutes      int64           `json:"interval_minutes"`      // scheduled attempt spacing minutes
	Channel              string          `json:"channel"`               // configured delivery platform
	CredentialConfigured bool            `json:"credential_configured"` // credential presence flag only
	Destination          string          `json:"destination"`           // configured administrator selected destination
	Channels             []channelStatus `json:"channels"`              // safe manual delivery platform options
	LastAttempt          string          `json:"last_attempt"`          // latest admitted attempt RFC3339
	LastSent             string          `json:"last_sent"`             // latest confirmed delivery RFC3339
	LastSentChannel      string          `json:"last_sent_channel"`     // platform of the latest confirmed delivery
	LastSentDestination  string          `json:"last_sent_destination"` // destination of the latest confirmed delivery
	MessageID            string          `json:"message_id"`            // latest confirmed message identifier
	LastError            string          `json:"last_error"`            // safe delivery failure summary
	CollectedAt          string          `json:"collected_at"`          // successful catalog retrieval RFC3339
	GroupCount           int             `json:"group_count"`           // groups shown in image
	TotalGroups          int             `json:"total_groups"`          // total public catalog groups
	Stale                bool            `json:"stale"`                 // saved report requires refresh
	Warning              string          `json:"warning"`               // safe preview freshness explanation
	Image                string          `json:"image"`                 // preview PNG data URL
}

// channelStatus exposes destination readiness for each supported manual sending platform.
type channelStatus struct {
	Channel              string `json:"channel"`               // supported delivery platform name
	CredentialConfigured bool   `json:"credential_configured"` // platform credential presence only
	Destination          string `json:"destination"`           // saved platform destination identifier
}

// sendRequest identifies the destination an administrator confirmed for a photo.
type sendRequest struct {
	Channel     string `json:"channel"`     // confirmed delivery platform
	Destination string `json:"destination"` // confirmed destination identifier
}

// sendReceipt returns confirmed provider identity independently of history persistence.
type sendReceipt struct {
	MessageID   string    `json:"message_id"`   // confirmed provider message identifier
	SentAt      time.Time `json:"sent_at"`      // provider confirmation receipt timestamp
	AttemptedAt time.Time `json:"attempted_at"` // admitted send attempt timestamp
	Channel     string    `json:"channel"`      // confirmed delivery platform name
	Destination string    `json:"destination"`  // confirmed delivery destination identifier
	Warning     string    `json:"warning"`      // safe receipt persistence diagnostic
}

// Handler returns the host-facing administrator API with independent role checks.
// Every route checks the host caller role before reading settings or plugin state.
// Preview, send, and scheduled work share one operation lock, so a competing
// administrator request receives 409 rather than waiting to build or post a
// duplicate image. Each accepted request keeps the lock through its full handler
// path, including host storage and catalog calls.
//
// Status reads may use the latest saved report, while preview refresh explicitly
// collects new catalog data. Send performs its own refresh and records ambiguous
// delivery separately; route errors retain that outcome for the administrator.
func (app *reporter) Handler() http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		caller, ok := sdk.CallerFrom(request.Context())
		if !ok || caller.Role != "admin" {
			sdk.WriteJSON(response, http.StatusForbidden, map[string]string{"message": "仅管理员可管理渠道播报"})
			return
		}
		if !app.mu.TryLock() {
			sdk.WriteJSON(response, http.StatusConflict, map[string]string{"message": "正在生成或发送图片，请稍后重试"})
			return
		}
		defer app.mu.Unlock()
		settings, err := readSettings(app.env.Config)
		if err != nil {
			sdk.WriteJSON(response, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		switch request.Method + " " + request.URL.Path {
		case "GET /admin/status":
			app.preview(response, request, settings, false)
		case "POST /admin/preview":
			app.preview(response, request, settings, true)
		case "POST /admin/send":
			confirmation, err := readSendRequest(response, request)
			if err != nil {
				sdk.WriteJSON(response, http.StatusBadRequest, map[string]string{"message": "请刷新预览并确认目标群或频道"})
				return
			}
			selected, err := settings.forChannel(confirmation.Channel)
			if err != nil {
				sdk.WriteJSON(response, http.StatusBadRequest, map[string]string{"message": err.Error()})
				return
			}
			if !selected.CredentialConfigured || selected.Destination == "" {
				sdk.WriteJSON(response, http.StatusBadRequest, map[string]string{"message": "请在插件配置中补全所选平台的机器人凭据和目标"})
				return
			}
			if confirmation.Destination != selected.Destination {
				// Reject a destination changed after confirmation instead of redirecting the photo to a different channel.
				sdk.WriteJSON(response, http.StatusConflict, map[string]string{"message": "目标群或频道已更改，请刷新预览并重新确认"})
				return
			}
			previous, err := app.readDelivery(request.Context())
			if err != nil {
				app.unavailable(response, "read delivery", err)
				return
			}
			sent, err := app.send(request.Context(), selected, previous)
			var saveFailure *receiptSaveError
			if err != nil && !errors.As(err, &saveFailure) {
				app.env.Logger.Error("channel broadcast failed", "error", err)
				message := safeSendError(err)
				sdk.WriteJSON(response, http.StatusBadGateway, map[string]string{"message": message})
				return
			}
			receipt := sendReceipt{
				MessageID: string(sent.MessageID), SentAt: sent.SentAt,
				AttemptedAt: sent.AttemptedAt, Channel: sent.Channel,
				Destination: sent.Destination,
			}
			if saveFailure != nil {
				app.env.Logger.Error("broadcast sent but receipt save failed", "error", saveFailure)
				receipt.Warning = safeSendError(saveFailure)
			}
			sdk.WriteJSON(response, http.StatusOK, receipt)
		default:
			http.NotFound(response, request)
		}
	})
}

// readSendRequest accepts exactly one bounded JSON object naming the confirmed destination.
// Malformed, oversized, unknown-field, and trailing data fail before any delivery attempt
// is persisted, so an invalid client request cannot consume the configured send interval.
func readSendRequest(response http.ResponseWriter, request *http.Request) (sendRequest, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(response, request.Body, maxSendBodyBytes))
	decoder.DisallowUnknownFields()
	var value sendRequest
	if err := decoder.Decode(&value); err != nil {
		return sendRequest{}, fmt.Errorf("decode send confirmation: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return sendRequest{}, fmt.Errorf("send confirmation contains trailing JSON")
		}
		return sendRequest{}, fmt.Errorf("read send confirmation end: %w", err)
	}
	if value.Channel == "" || value.Destination == "" {
		return sendRequest{}, fmt.Errorf("send confirmation has no destination")
	}
	return value, nil
}

// preview responds with safe settings and a freshly rendered or saved image.
// A status read can display the latest successful snapshot, while an explicit
// refresh first requests current public data. If that request fails, the handler
// keeps the old collection and observation times visible and labels the image as stale.
//
// The caller holds the shared operation lock through status lookup, collection,
// fallback reading, and rendering. This prevents a slower earlier refresh from
// replacing a later preview or overlapping a provider send. An initial status
// read without saved data returns an empty state; an explicit refresh without
// history returns an error rather than drawing invented observations.
func (app *reporter) preview(response http.ResponseWriter, request *http.Request, settings settings, refresh bool) {
	ctx := request.Context()
	status, err := app.status(ctx, settings)
	if err != nil {
		app.unavailable(response, "read broadcast status", err)
		return
	}
	value, err := app.savedReport(ctx)
	if refresh {
		value, err = app.refresh(ctx)
		if err != nil {
			app.env.Logger.Warn("channel catalog refresh failed", "error", err)
			// Saved observations keep the preview useful during catalog outages while their original timestamps and stale banner remain visible.
			value, err = app.savedReport(ctx)
			status.Stale = true
			status.Warning = "目录刷新失败，当前显示上次成功保存的数据。"
		}
	}
	if err != nil {
		if refresh {
			app.unavailable(response, "generate first preview", err)
			return
		}
		status.Warning = "还没有状态图，请点击刷新预览。"
		sdk.WriteJSON(response, http.StatusOK, status)
		return
	}
	if !refresh && time.Since(value.CollectedAt) > settings.Interval {
		status.Stale = true
		status.Warning = "当前为历史预览，可点击刷新预览更新目录。"
	}
	picture, err := renderPNG(value, settings.Title, settings.Location, status.Stale)
	if err != nil {
		app.unavailable(response, "render preview", err)
		return
	}
	status.CollectedAt = value.CollectedAt.Format(time.RFC3339)
	status.GroupCount = len(value.Groups)
	status.TotalGroups = value.TotalGroups
	status.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture)
	response.Header().Set("Cache-Control", "no-store")
	sdk.WriteJSON(response, http.StatusOK, status)
}

// status reads configuration flags and the last persisted delivery outcome.
// Token presence is the only credential information returned. Missing timestamps
// remain empty strings, letting the management page distinguish a first attempt.
func (app *reporter) status(ctx context.Context, settings settings) (pageStatus, error) {
	previous, err := app.readDelivery(ctx)
	if err != nil {
		return pageStatus{}, err
	}
	value := pageStatus{
		Title: settings.Title, Enabled: settings.Enabled,
		IntervalMinutes: int64(settings.Interval / time.Minute),
		Channel:         settings.Channel, CredentialConfigured: settings.CredentialConfigured,
		Destination:     settings.Destination,
		LastSentChannel: previous.Channel, LastSentDestination: previous.Destination,
		MessageID: string(previous.MessageID), LastError: previous.Error,
	}
	for _, channel := range []string{"telegram", "qq"} {
		selected, err := settings.forChannel(channel)
		if err != nil {
			return pageStatus{}, err
		}
		value.Channels = append(value.Channels, channelStatus{
			Channel: channel, CredentialConfigured: selected.CredentialConfigured,
			Destination: selected.Destination,
		})
	}
	if !previous.AttemptedAt.IsZero() {
		value.LastAttempt = previous.AttemptedAt.Format(time.RFC3339)
	}
	if !previous.SentAt.IsZero() {
		value.LastSent = previous.SentAt.Format(time.RFC3339)
	}
	return value, nil
}

// unavailable logs an internal operation error and writes safe administrator guidance.
// The operation label identifies the failing stage without exposing credentials.
// Callers use this response for host-storage, catalog, and PNG rendering failures.
func (app *reporter) unavailable(response http.ResponseWriter, operation string, err error) {
	app.env.Logger.Error(fmt.Sprintf("channel report: %s", operation), "error", err)
	sdk.WriteJSON(response, http.StatusServiceUnavailable, map[string]string{"message": "状态图暂时无法生成，请检查插件日志后重试"})
}
