package upstream

import (
	"net/http"
	"strings"
)

// capability_error.go classifies upstream capability rejections that name a
// model or media generation scope instead of the whole provider account.
// Compatible relays report these failures with several status codes and both
// English and Chinese wording, so classification requires an explicit
// capability phrase after normalization rather than trusting status alone.
//
// Account, billing, content, and request-parameter failures share some of the
// same words, such as "not supported" for a reasoning parameter. Those
// exclusions run before the positive phrases so a capability match always
// describes the requested model or media endpoint. Callers use the returned
// kind to keep any cooldown on that scope and never widen it to the provider.

// Capability kinds distinguish model scope from media generation scopes so
// health handling can add the dedicated image scope when appropriate.
const (
	CapabilityErrorNone            CapabilityErrorKind = iota // not a capability rejection
	CapabilityErrorModel                                      // requested model unsupported or missing
	CapabilityErrorImageGeneration                            // image generation not enabled or wrong endpoint
	CapabilityErrorVideoGeneration                            // video generation not enabled or wrong endpoint
	CapabilityErrorAudioGeneration                            // audio generation not enabled or wrong endpoint
	CapabilityErrorMediaEndpoint                              // media model must use a media endpoint
)

// capabilityExclusionPhrases names account, billing, content, authentication,
// and request-parameter failures that must not become capability cooldowns.
// Matching runs on normalized text, where underscores and hyphens are spaces.
var capabilityExclusionPhrases = []string{
	// Account and billing state applies to the whole credential, not one model.
	"insufficient balance", "insufficient quota", "insufficient funds",
	"insufficient credits", "credit balance", "balance is insufficient",
	"余额不足", "额度不足", "配额不足", "欠费", "quota exceeded",
	"quota exhausted", "billing", "payment required", "account suspended",
	"account has been suspended", "account disabled", "account deactivated",
	"organization disabled", "organization has been disabled",
	"workspace deactivated", "deactivated workspace", "账号已暂停",
	"账户已暂停", "账号被禁用", "账户被禁用", "账号已停用",
	// Authentication failures describe the credential rather than a model.
	"invalid api key", "api key is invalid", "api key invalid",
	"authentication failed", "invalid authentication", "unauthorized",
	// Content decisions reject this request's content, not the capability.
	"content policy", "content rejected", "content moderation",
	"safety policy", "moderation", "内容审核", "内容拒绝", "违规内容",
	// Parameter rejections name one request option the model cannot accept.
	"reasoning effort", "function call", "function calling", "tool choice",
	"thinking budget", "tools parameter", "audio input", "video input", "image input",
	"input audio", "input video", "unsupported parameter",
	"parameter is not supported", "parameter not supported",
	"does not support the parameter", "invalid parameter",
	"does not support reasoning", "does not support thinking",
	"temperature", "max tokens", "context length", "context window",
	"rate limit", "too many requests",
	// Codex plan gating has endpoint-specific model semantics in health
	// handling, including preserving an image model seen through text.
	"model is not supported when using codex",
}

// CapabilityErrorKind identifies the narrow scope an upstream capability
// rejection applies to. The zero value means the response is not a recognized
// capability rejection and ordinary health policy may classify it.
type CapabilityErrorKind int

// ClassifyCapabilityError reports the narrow scope named by an upstream
// capability rejection. Only 400, 403, 404, and 422 responses with explicit
// model or media wording match; account, billing, content, authentication,
// and parameter failures return CapabilityErrorNone even when they reuse
// words such as "not supported". A matched kind tells health handling to cool
// only that model or media scope for the provider.
func ClassifyCapabilityError(statusCode int, body []byte) CapabilityErrorKind {
	switch statusCode {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity:
	default:
		return CapabilityErrorNone
	}
	normalized := NormalizeModelErrorBody(body)
	if normalized == "" {
		return CapabilityErrorNone
	}
	for _, phrase := range capabilityExclusionPhrases {
		if strings.Contains(normalized, phrase) {
			return CapabilityErrorNone
		}
	}
	if kind := classifyMediaCapabilityError(normalized); kind != CapabilityErrorNone {
		return kind
	}
	if classifyModelCapabilityError(statusCode, normalized) {
		return CapabilityErrorModel
	}
	return CapabilityErrorNone
}

// IsCapabilityError reports whether ClassifyCapabilityError recognizes the
// response as a model or media capability rejection.
func IsCapabilityError(statusCode int, body []byte) bool {
	return ClassifyCapabilityError(statusCode, body) != CapabilityErrorNone
}

// classifyMediaCapabilityError matches generation-not-enabled wording and
// media endpoint redirects in normalized English or Chinese text. The media
// family is selected from the named generation type or endpoint so image
// failures can also cool the dedicated image scope.
func classifyMediaCapabilityError(normalized string) CapabilityErrorKind {
	// Endpoint redirects name the correct media route directly. Chinese relay
	// wording pairs a media-model statement with that route, while English
	// wording asks the caller to use it.
	endpointKind := CapabilityErrorNone
	switch {
	case strings.Contains(normalized, "/v1/images/generations"),
		strings.Contains(normalized, "/v1/images/edits"):
		endpointKind = CapabilityErrorImageGeneration
	case strings.Contains(normalized, "/v1/videos"):
		endpointKind = CapabilityErrorVideoGeneration
	case strings.Contains(normalized, "/v1/audio"):
		endpointKind = CapabilityErrorAudioGeneration
	}
	if endpointKind != CapabilityErrorNone &&
		(strings.Contains(normalized, "请改用") ||
			strings.Contains(normalized, "请使用") ||
			strings.Contains(normalized, "媒体能力") ||
			strings.Contains(normalized, "媒体模型") ||
			strings.Contains(normalized, "是 video 模型") ||
			strings.Contains(normalized, "是video模型") ||
			strings.Contains(normalized, "please use") ||
			strings.Contains(normalized, "use the /v1/") ||
			strings.Contains(normalized, "use /v1/")) {
		return endpointKind
	}
	if strings.Contains(normalized, "媒体能力") &&
		(strings.Contains(normalized, "改用") || strings.Contains(normalized, "端点")) {
		return CapabilityErrorMediaEndpoint
	}

	notEnabled := strings.Contains(normalized, "not enabled") ||
		strings.Contains(normalized, "not available for this group") ||
		strings.Contains(normalized, "未开通") ||
		strings.Contains(normalized, "未启用") ||
		strings.Contains(normalized, "未开启")
	unsupported := strings.Contains(normalized, "not supported") ||
		strings.Contains(normalized, "unsupported") ||
		strings.Contains(normalized, "不支持")
	if !notEnabled && !unsupported {
		return CapabilityErrorNone
	}
	switch {
	case strings.Contains(normalized, "image generation"),
		strings.Contains(normalized, "生图"),
		strings.Contains(normalized, "图片生成"),
		strings.Contains(normalized, "图像生成"),
		strings.Contains(normalized, "生成图片"),
		strings.Contains(normalized, "生成图像"):
		return CapabilityErrorImageGeneration
	case strings.Contains(normalized, "video generation"),
		strings.Contains(normalized, "视频生成"),
		strings.Contains(normalized, "生成视频"):
		return CapabilityErrorVideoGeneration
	case strings.Contains(normalized, "audio generation"),
		strings.Contains(normalized, "音频生成"),
		strings.Contains(normalized, "生成音频"):
		return CapabilityErrorAudioGeneration
	case strings.Contains(normalized, "generation is not enabled"),
		strings.Contains(normalized, "generation not enabled"):
		// A bare generation denial still names a media capability even when the
		// relay omits which medium the group lacks.
		return CapabilityErrorMediaEndpoint
	}
	return CapabilityErrorNone
}

// classifyModelCapabilityError matches explicit unsupported, missing, or
// not-enabled model wording in normalized text. A bare endpoint 404 does not
// match, and parameter wording has already been excluded by the caller.
func classifyModelCapabilityError(statusCode int, normalized string) bool {
	phrases := []string{
		"current group does not support the requested model",
		"group does not support the requested model",
		"group does not support this model",
		"group does not support model",
		"does not support the requested model",
		"does not support this model",
		"not supported by any configured provider",
		"not supported by any configured account",
		"not supported by any provider",
		"not supported by any account",
		"model is not supported",
		"model not supported",
		"unsupported model",
		"model is unsupported",
		"model unsupported",
		"not a supported model",
		"model is not enabled",
		"model not enabled",
		"not enabled for this group",
		"model is not available for this group",
		"model not available for this group",
		"model not found",
		"unknown model",
		"no such model",
		"model does not exist",
		"model doesn't exist",
		"model not exist",
		"requested model was not found",
		"model was not found",
		"模型不存在",
		"模型已下线",
		"不存在或已下线",
		"模型不支持",
		"不支持该模型",
		"不支持此模型",
		"当前分组不支持",
		"分组不支持该模型",
		"分组不支持此模型",
		"模型未开通",
		"该模型未开通",
		"此模型未开通",
	}
	for _, phrase := range phrases {
		if strings.Contains(normalized, phrase) {
			return true
		}
	}
	// "The model <name> does not exist" separates the model mention from the
	// missing wording, so accept that pair only when both parts are present.
	if strings.Contains(normalized, "model") &&
		(strings.Contains(normalized, "does not exist") ||
			strings.Contains(normalized, "doesn't exist")) {
		return true
	}
	// Preserve the established strict 404 detector for spellings such as a
	// model_not_found code beside a separate not-found message.
	return statusCode == http.StatusNotFound &&
		strings.Contains(normalized, "model") &&
		containsModelNotFoundKeyword(normalized)
}
