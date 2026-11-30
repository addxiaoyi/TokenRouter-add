package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// qq.go sends report PNGs through the official QQ bot group API. The flow obtains
// an access token, uploads the image for the selected group, and sends its file
// reference as one rich-media message. QQ's API returns string message IDs and
// embeds business errors in JSON; responses are bounded and diagnostics avoid
// returning provider text or credentials to the administrator.

const (
	// QQ endpoints stay fixed so administrator-controlled values never select an outbound host.
	qqTokenURL    = "https://api.bot.qq.com/app/getAppAccessToken"
	qqGroupURL    = "https://api.bot.qq.com/v2/groups/"
	qqMessageURL  = "/messages"
	qqSendTimeout = 45 * time.Second

	// The upload size follows QQ's documented direct-binary limit; response bytes are bounded before decoding.
	qqUploadLimit    = 5 * 1024 * 1024
	qqResponseLimit  = 64 * 1024
	qqRequestTimeout = 20 * time.Second
)

// qqHTTPClient limits each official API request and refuses provider redirects.
var qqHTTPClient = &http.Client{
	Timeout: qqRequestTimeout,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// qqTokenRequest holds the official QQ application credentials for server-side token exchange.
type qqTokenRequest struct {
	AppID        string `json:"appId"`        // bot application identifier
	ClientSecret string `json:"clientSecret"` // host-decrypted application secret
}

// qqTokenResponse contains the short-lived access token returned by QQ.
type qqTokenResponse struct {
	AccessToken string `json:"access_token"` // token used in official API authorization
}

// qqUploadRequest carries the PNG bytes to the group-scoped rich-media upload endpoint.
type qqUploadRequest struct {
	FileType int    `json:"file_type"`    // 1 selects an image
	FileName string `json:"file_name"`    // uploaded report name
	FileData string `json:"file_data"`    // base64-encoded PNG bytes
	SendNow  bool   `json:"srv_send_msg"` // false requests a reference for the next API call
}

// qqUploadResponse carries the opaque file reference required by QQ's message API.
type qqUploadResponse struct {
	FileInfo string `json:"file_info"` // provider-issued rich-media reference
}

// qqMessageRequest describes a QQ group rich-media message.
type qqMessageRequest struct {
	MessageType int         `json:"msg_type"` // 7 selects a rich-media message
	Media       qqMediaInfo `json:"media"`    // uploaded file reference
}

// qqMediaInfo identifies the uploaded image to the group message endpoint.
type qqMediaInfo struct {
	FileInfo string `json:"file_info"` // opaque reference from the upload endpoint
}

// qqMessageResponse contains the confirmed QQ message identifier.
type qqMessageResponse struct {
	ID string `json:"id"` // provider message identifier
}

// sendQQImage uploads one bounded PNG and sends its reference to the configured QQ group.
// The caller holds the reporter lock and has already persisted the attempt. The
// upload is limited to QQ's documented direct-binary size; each provider request
// is sent once, and the three-step exchange shares a 45-second budget. A lost
// response stays uncertain and requires checking the group before a manual retry.
// A valid message ID confirms the final send.
func sendQQImage(ctx context.Context, settings settings, picture []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, qqSendTimeout)
	defer cancel()

	if len(picture) > qqUploadLimit {
		return "", &channelError{message: "QQ 状态图超过官方直传大小限制，请缩小图片后重试"}
	}
	token, err := qqAccessToken(ctx, settings.QQAppID, settings.QQAppSecret)
	if err != nil {
		return "", err
	}
	groupURL := qqGroupURL + url.PathEscape(settings.QQGroupOpenID)
	var upload qqUploadResponse
	err = postQQJSON(ctx, groupURL+"/files", token, qqUploadRequest{
		FileType: 1, FileName: "channels.png",
		FileData: base64.StdEncoding.EncodeToString(picture), SendNow: false,
	}, &upload)
	if err != nil {
		return "", err
	}
	if upload.FileInfo == "" {
		return "", &channelError{message: "QQ 图片上传结果无法确认，请先检查目标群再重试"}
	}
	var receipt qqMessageResponse
	err = postQQJSON(ctx, groupURL+qqMessageURL, token, qqMessageRequest{
		MessageType: 7, Media: qqMediaInfo{FileInfo: upload.FileInfo},
	}, &receipt)
	if err != nil {
		return "", err
	}
	if receipt.ID == "" {
		return "", &channelError{message: "QQ 未返回消息编号，请先检查目标群再重试"}
	}
	return receipt.ID, nil
}

// qqAccessToken obtains the server-side credential required by QQ's group APIs.
func qqAccessToken(ctx context.Context, appID string, secret string) (string, error) {
	var receipt qqTokenResponse
	if err := postQQJSON(ctx, qqTokenURL, "", qqTokenRequest{AppID: appID, ClientSecret: secret}, &receipt); err != nil {
		return "", err
	}
	if receipt.AccessToken == "" {
		return "", &channelError{message: "QQ 未返回访问凭据，请检查 AppID 和 AppSecret"}
	}
	return receipt.AccessToken, nil
}

// postQQJSON posts one JSON request, checks HTTP and business status, and decodes the bounded response.
// QQ reports some API failures in code or err_code even when HTTP returns 200. The
// helper checks both signals before decoding endpoint data, and emits only the
// numeric code in controlled diagnostics. Request URLs are fixed by the caller
// to official API origins; redirects and oversized responses are rejected so
// credential headers and response content stay within the intended exchange.
func postQQJSON(ctx context.Context, endpoint string, token string, input any, output any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode QQ request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return &channelError{message: "QQ 请求配置无效，请检查机器人设置"}
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "QQBot "+token)
	}
	reply, err := qqHTTPClient.Do(request)
	if err != nil {
		return &channelError{message: "QQ 请求结果未知，请先检查目标群再重试"}
	}
	defer reply.Body.Close()
	response, err := io.ReadAll(io.LimitReader(reply.Body, qqResponseLimit+1))
	if err != nil {
		return &channelError{message: "QQ 响应无法确认，请检查插件日志"}
	}
	if len(response) > qqResponseLimit {
		return &channelError{message: "QQ 响应超出大小限制，请检查插件日志"}
	}
	if err := checkQQStatus(reply.StatusCode, response); err != nil {
		return err
	}
	if err := json.Unmarshal(response, output); err != nil {
		return &channelError{message: "QQ 响应格式无法确认，请检查插件日志"}
	}
	return nil
}

// checkQQStatus reports HTTP failures and QQ's JSON business error code without exposing provider messages.
func checkQQStatus(status int, response []byte) error {
	var envelope struct {
		Code    int64 `json:"code"`     // token or legacy business error
		ErrCode int64 `json:"err_code"` // current OpenAPI business error
	}
	if err := json.Unmarshal(response, &envelope); err != nil {
		if status < http.StatusOK || status >= http.StatusMultipleChoices {
			return &channelError{message: fmt.Sprintf("QQ 拒绝请求（HTTP %d），请检查机器人权限和目标群", status)}
		}
		return &channelError{message: "QQ 响应格式无法确认，请检查插件日志"}
	}
	code := envelope.ErrCode
	if code == 0 {
		code = envelope.Code
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices || code != 0 {
		return &channelError{message: fmt.Sprintf("QQ 拒绝请求（HTTP %d，错误码 %d），请检查机器人权限、目标群和发送频率", status, code)}
	}
	return nil
}
