package oauthconnections

// Notification senders for Feishu, Discord, and Telegram. The caller
// supplies the bot/tenant token and destination id from its own
// configuration; nothing here reads user OAuth grants. Tokens travel only
// in the Authorization header, except Telegram whose Bot API puts the
// token in the URL path — transport errors are sanitized in httpCore so
// that URL never surfaces in an error message.

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// Notifier sends a plain-text notification to a destination id
// (Feishu chat_id, Discord channel id, Telegram chat id).
type Notifier interface {
	Send(ctx context.Context, destinationID, text string) error
}

// DMNotifier additionally delivers to a bound user subject directly,
// creating the private channel first where the provider requires one.
type DMNotifier interface {
	Notifier
	SendDM(ctx context.Context, userID, text string) error
}

// --------------------------------------------------------------- Feishu

// FeishuNotifier sends via the Feishu IM API with a tenant/user token.
type FeishuNotifier struct {
	client *FeishuClient
}

func NewFeishuNotifier(token string, opts ...ClientOption) (*FeishuNotifier, error) {
	c, err := NewFeishuClient(token, opts...)
	if err != nil {
		return nil, err
	}
	return &FeishuNotifier{client: c}, nil
}

// Send posts a text message to a chat (receive_id_type=chat_id).
func (n *FeishuNotifier) Send(ctx context.Context, chatID, text string) error {
	return n.send(ctx, "chat_id", chatID, text)
}

// SendDM posts directly to a user's open_id; Feishu opens the private
// chat implicitly, so no chat creation step exists.
func (n *FeishuNotifier) SendDM(ctx context.Context, openID, text string) error {
	return n.send(ctx, "open_id", openID, text)
}

// send posts one text message addressed by the given receive_id_type.
func (n *FeishuNotifier) send(ctx context.Context, receiveIDType, receiveID, text string) error {
	if !validOpaqueID(receiveID) {
		return errors.New("oauthconnections: invalid feishu receive id")
	}
	if err := boundedText(text, 10000, "notification text"); err != nil {
		return err
	}
	content, _ := json.Marshal(map[string]string{"text": text})
	body := map[string]any{
		"receive_id": receiveID,
		"msg_type":   "text",
		"content":    string(content),
	}
	q := url.Values{"receive_id_type": {receiveIDType}}
	return n.client.call(ctx, "POST", "im/v1/messages", q, body, nil)
}

// -------------------------------------------------------------- Discord

// DiscordNotifier sends via the Discord API with a bot token.
type DiscordNotifier struct {
	core  httpCore
	token string
	base  string
}

func NewDiscordNotifier(botToken string, opts ...ClientOption) (*DiscordNotifier, error) {
	if err := requireToken(botToken); err != nil {
		return nil, err
	}
	return &DiscordNotifier{core: newCore("discord", opts), token: botToken,
		base: "https://discord.com/api/v10"}, nil
}

func validSnowflake(s string) bool {
	if len(s) < 5 || len(s) > 25 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// SendDM opens (or reuses) the DM channel with the bound user, then
// posts there. A user subject is not a channel id, so sending to it
// directly always failed before this step existed.
func (n *DiscordNotifier) SendDM(ctx context.Context, userID, text string) error {
	if !validSnowflake(userID) {
		return errors.New("oauthconnections: invalid discord user id")
	}
	raw, err := joinURL(n.base, "users/@me/channels")
	if err != nil {
		return err
	}
	var channel struct {
		ID string `json:"id"`
	}
	if err := n.core.doJSON(ctx, "POST", raw, "Bot "+n.token, nil,
		map[string]any{"recipient_id": userID}, &channel); err != nil {
		return err
	}
	if !validSnowflake(channel.ID) {
		return &ProviderError{Provider: "discord", Status: 0}
	}
	return n.Send(ctx, channel.ID, text)
}

// Send posts a message to a channel. Mentions are disabled so
// notification text can never ping @everyone or roles.
func (n *DiscordNotifier) Send(ctx context.Context, channelID, text string) error {
	if !validSnowflake(channelID) {
		return errors.New("oauthconnections: invalid discord channel id")
	}
	if err := boundedText(text, 2000, "notification text"); err != nil {
		return err
	}
	raw, err := joinURL(n.base, "channels/"+channelID+"/messages")
	if err != nil {
		return err
	}
	body := map[string]any{
		"content":          text,
		"allowed_mentions": map[string]any{"parse": []string{}},
	}
	return n.core.doJSON(ctx, "POST", raw, "Bot "+n.token, nil, body, nil)
}

// ------------------------------------------------------------- Telegram

// TelegramNotifier sends via the Telegram Bot API.
type TelegramNotifier struct {
	core  httpCore
	token string
	base  string
}

func NewTelegramNotifier(botToken string, opts ...ClientOption) (*TelegramNotifier, error) {
	if err := requireToken(botToken); err != nil {
		return nil, err
	}
	// Bot tokens look like "<digits>:<35 chars>"; validate shape so a
	// malformed token cannot smuggle path segments into the URL.
	id, secret, ok := strings.Cut(botToken, ":")
	if !ok || !validSnowflake(id) || len(secret) < 20 || len(secret) > 100 {
		return nil, errors.New("oauthconnections: malformed telegram bot token")
	}
	for _, r := range secret {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-':
		default:
			return nil, errors.New("oauthconnections: malformed telegram bot token")
		}
	}
	return &TelegramNotifier{core: newCore("telegram", opts), token: botToken,
		base: "https://api.telegram.org"}, nil
}

func validTelegramChatID(s string) bool {
	if strings.HasPrefix(s, "@") {
		return validSegment(s[1:])
	}
	digits := strings.TrimPrefix(s, "-")
	if digits == "" || len(digits) > 25 {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Send posts a message to a chat id (numeric, may be negative for
// groups) or @channel username. No parse_mode: text is literal.
func (n *TelegramNotifier) Send(ctx context.Context, chatID, text string) error {
	if !validTelegramChatID(chatID) {
		return errors.New("oauthconnections: invalid telegram chat id")
	}
	if err := boundedText(text, 4096, "notification text"); err != nil {
		return err
	}
	raw, err := joinURL(n.base, "bot"+n.token+"/sendMessage")
	if err != nil {
		return err
	}
	body := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	data, err := n.core.do(ctx, "POST", raw, "", nil, body)
	if err != nil {
		return err
	}
	var resp struct {
		OK bool `json:"ok"`
	}
	if err := jsonUnmarshal(data, &resp); err != nil || !resp.OK {
		return &ProviderError{Provider: "telegram", Status: 0}
	}
	return nil
}
