package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/TokenFlux/TokenRouter/plugin-sdk/go/sdk"
)

// main.go connects the status reporter to the host plugin lifecycle and provides
// an offline rendering command for exported public catalogs. Runtime state lives
// in the host KV store, while each request holds the operation lock through its
// catalog refresh, rendering, or configured channel delivery. Concurrent actions
// receive a busy response instead of queuing repeated channel posts.
//
// The host invokes the scheduled task every minute, but the persisted last
// attempt determines whether the configured interval has elapsed. Both successful
// and uncertain deliveries consume an interval, so a lost remote response does
// not cause minute-by-minute duplicate messages. Installation leaves scheduling
// disabled, and manual sending remains an explicit administrator action.

// reporter owns the host connection and serializes image and delivery operations.
type reporter struct {
	env *sdk.Env   // connected host environment
	mu  sync.Mutex // shared operation admission lock
}

// settings contains validated presentation and channel destination configuration.
type settings struct {
	Title                string         // image heading text
	Location             *time.Location // timestamp presentation timezone
	Channel              string         // scheduled or manually selected platform
	TelegramToken        string         // host-decrypted Telegram credential
	TelegramChatID       string         // explicit Telegram destination
	QQAppID              string         // official QQ bot application identifier
	QQAppSecret          string         // host-decrypted official QQ bot credential
	QQGroupOpenID        string         // official QQ group destination identifier
	Destination          string         // selected channel destination for confirmation
	CredentialConfigured bool           // whether selected channel credentials are complete
	Enabled              bool           // scheduled sending switch
	Interval             time.Duration  // minimum scheduled attempt spacing
}

// main starts the host protocol or renders an exported catalog to disk.
// The render command accepts an envelope file and destination PNG; failures
// produce stderr diagnostics and a nonzero process exit status.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "render" {
		if err := renderFile(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	sdk.Serve(&reporter{})
}

// renderFile renders a public marketplace envelope without connecting to a host.
// Input observations remain unchanged, while the collection timestamp records
// when this command read the export. The optional title defaults to Helstare.
func renderFile(args []string) error {
	if len(args) < 2 || len(args) > 3 {
		return fmt.Errorf("usage: plugin render catalog.json report.png [title]")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read catalog: %w", err)
	}
	report, err := parseCatalog(raw, time.Now())
	if err != nil {
		return err
	}
	title := "Helstare"
	if len(args) == 3 {
		title = args[2]
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return err
	}
	picture, err := renderPNG(report, title, location, false)
	if err != nil {
		return err
	}
	return os.WriteFile(args[1], picture, 0o644)
}

// Init attaches the host environment after verifying the configured image timezone.
// Catalog access happens on preview or send, so a temporarily unavailable
// marketplace does not prevent the administrator from opening plugin settings.
func (app *reporter) Init(_ context.Context, env *sdk.Env) error {
	if _, err := readSettings(env.Config); err != nil {
		return err
	}
	app.env = env
	return nil
}

// ConfigChanged validates newly published settings using the same initialization rules.
// The host owns persistence and supplies a live configuration handle; invalid
// settings remain visible as configuration errors until an administrator repairs them.
func (app *reporter) ConfigChanged(_ context.Context, config sdk.Config) error {
	_, err := readSettings(config)
	return err
}

// RunTask sends a fresh report only when scheduling is enabled and due. The host
// calls this task every minute; the persisted attempt timestamp determines the
// configured interval across process restarts. The reporter lock is shared with
// preview and manual-send requests, so a busy operation defers this tick without
// waiting or posting a second image. Catalog failures leave the channel untouched.
func (app *reporter) RunTask(ctx context.Context, name string, _ time.Time) error {
	if name != "broadcast" {
		return fmt.Errorf("unknown task %q", name)
	}
	if !app.mu.TryLock() {
		return nil
	}
	defer app.mu.Unlock()
	settings, err := readSettings(app.env.Config)
	if err != nil || !settings.Enabled {
		return err
	}
	delivery, err := app.readDelivery(ctx)
	if err != nil {
		return err
	}
	if time.Since(delivery.AttemptedAt) < settings.Interval {
		return nil
	}
	_, err = app.send(ctx, settings, delivery)
	return err
}

// readSettings obtains host-managed configuration and validates runtime-dependent values.
// A missing title, timezone, or interval uses the manifest default. Enabling
// scheduling requires the selected platform's credentials and destination, while
// preview exposes both platform states even before either platform is configured.
func readSettings(config sdk.Config) (settings, error) {
	value := settings{
		Title: config.String("title"), Channel: config.String("channel"),
		TelegramToken: config.Secret("bot_token"), TelegramChatID: config.String("chat_id"),
		QQAppID: config.String("qq_app_id"), QQAppSecret: config.Secret("qq_app_secret"),
		QQGroupOpenID: config.String("qq_group_openid"), Enabled: config.Bool("enabled"),
	}
	if value.Channel == "" {
		value.Channel = "telegram"
	}
	if value.Title == "" {
		value.Title = "Helstare"
	}
	zone := config.String("timezone")
	if zone == "" {
		zone = "Asia/Shanghai"
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return settings{}, fmt.Errorf("图片时区无效，请使用 Asia/Shanghai 等 IANA 时区")
	}
	value.Location = location
	minutes := config.Int("interval_minutes")
	if minutes == 0 {
		minutes = 60
	}
	if minutes < 5 || minutes > 1440 {
		return settings{}, fmt.Errorf("播报间隔应为 5 到 1440 分钟")
	}
	value.Interval = time.Duration(minutes) * time.Minute
	value, err = value.forChannel(value.Channel)
	if err != nil {
		return settings{}, err
	}
	if value.Enabled && (!value.CredentialConfigured || value.Destination == "") {
		return settings{}, fmt.Errorf("开启定时播报前，请补全当前渠道的凭据和目标")
	}
	return value, nil
}

// forChannel selects one platform's credentials and destination on a settings copy.
// Manual sends use the requested platform while scheduled sends retain the saved
// channel. Credential presence excludes destination readiness so the page can
// explain which configuration is still required before sending.
func (value settings) forChannel(channel string) (settings, error) {
	value.Channel = channel
	switch channel {
	case "telegram":
		value.Destination = value.TelegramChatID
		value.CredentialConfigured = value.TelegramToken != ""
	case "qq":
		value.Destination = value.QQGroupOpenID
		value.CredentialConfigured = value.QQAppID != "" && value.QQAppSecret != ""
	default:
		return settings{}, fmt.Errorf("播报平台请选择 Telegram 或 QQ")
	}
	return value, nil
}
