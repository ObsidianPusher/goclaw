package wechat

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	wechatbot "github.com/corespeed-io/wechatbot/golang"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/channels"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

const (
	pairingDebounceTime = 60 * time.Second
	maxMessageLen       = 4096 // WeChat message length limit
)

// Channel connects to WeChat via official ClawBot (iLink protocol).
type Channel struct {
	*channels.BaseChannel
	config config.WeChatConfig
	bot    *wechatbot.Bot
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc

	// QR state
	lastQRMu      sync.RWMutex
	lastQRURL     string // QR code URL for scanning
	authenticated bool   // true once WeChat account is connected
	wxID          string // WeChat ID
}

// Compile-time interface assertion.
var _ channels.Channel = (*Channel)(nil)

// New creates a new WeChat channel from config.
func New(cfg config.WeChatConfig, msgBus *bus.MessageBus, pairingSvc store.PairingStore) (*Channel, error) {
	if cfg.AppID == "" {
		return nil, fmt.Errorf("wechat app_id is required")
	}
	if cfg.AppSecret == "" {
		return nil, fmt.Errorf("wechat app_secret is required")
	}

	base := channels.NewBaseChannel(channels.TypeWeChat, msgBus, cfg.AllowFrom)
	base.ValidatePolicy(cfg.DMPolicy, cfg.GroupPolicy)

	ch := &Channel{
		BaseChannel: base,
		config:      cfg,
	}
	ch.SetPairingService(pairingSvc)
	return ch, nil
}

// Start initializes the ClawBot client and connects to WeChat.
func (c *Channel) Start(ctx context.Context) error {
	slog.Info("starting wechat channel (clawbot ilink)")
	c.MarkStarting("Initializing WeChat connection")

	c.ctx, c.cancel = context.WithCancel(ctx)

	// Initialize wechatbot SDK
	credPath := filepath.Join(getDataDir(), "wechat_credentials.json")

	c.bot = wechatbot.New(wechatbot.Options{
		BaseURL:  c.config.APIBase,
		CredPath: credPath,
		LogLevel: "info",
		OnQRURL: func(url string) {
			c.lastQRMu.Lock()
			c.lastQRURL = url
			c.lastQRMu.Unlock()
			slog.Info("wechat: QR code ready", "url", url)
			c.MarkDegraded("Awaiting QR scan", "Scan QR code in WeChat app",
				channels.ChannelFailureKindAuth, false)
		},
		OnScanned: func() {
			slog.Info("wechat: QR code scanned")
			c.MarkDegraded("QR scanned", "Confirming login in WeChat app",
				channels.ChannelFailureKindAuth, false)
		},
		OnExpired: func() {
			slog.Warn("wechat: QR code expired")
			c.MarkDegraded("QR expired", "QR code expired, refresh to get new one",
				channels.ChannelFailureKindAuth, false)
		},
		OnError: func(err error) {
			slog.Error("wechat: error", "error", err)
		},
	})

	// Register message handler
	c.bot.OnMessage(c.handleIncomingMessage)

	// Login (will show QR if no valid credentials)
	go func() {
		creds, err := c.bot.Login(c.ctx, false)
		if err != nil {
			slog.Error("wechat: login failed", "error", err)
			c.MarkFailed("Login failed", err.Error(), channels.ChannelFailureKindAuth, false)
			return
		}

		c.lastQRMu.Lock()
		c.authenticated = true
		c.wxID = creds.UserID
		c.lastQRMu.Unlock()

		slog.Info("wechat: logged in", "user_id", creds.UserID, "account_id", creds.AccountID)
		c.SetRunning(true)
		c.MarkHealthy("Connected to WeChat")

		// Start message polling loop
		if err := c.bot.Run(c.ctx); err != nil {
			slog.Error("wechat: polling stopped", "error", err)
			c.MarkFailed("Polling stopped", err.Error(), channels.ChannelFailureKindNetwork, true)
		}
	}()

	return nil
}

// Stop gracefully shuts down the WeChat channel.
func (c *Channel) Stop(_ context.Context) error {
	slog.Info("stopping wechat channel")

	if c.cancel != nil {
		c.cancel()
	}
	if c.bot != nil {
		c.bot.Stop()
	}

	c.SetRunning(false)
	c.MarkStopped("Stopped")
	return nil
}

// Send delivers an outbound message to WeChat.
func (c *Channel) Send(ctx context.Context, msg bus.OutboundMessage) error {
	if c.bot == nil {
		return fmt.Errorf("wechat bot not initialized")
	}

	// Split long messages if needed
	chunks := splitMessage(msg.Content, maxMessageLen)

	for _, chunk := range chunks {
		if err := c.bot.Send(ctx, msg.ChatID, chunk); err != nil {
			return fmt.Errorf("send message to %s: %w", msg.ChatID, err)
		}
	}

	return nil
}

// GetLastQRURL returns the most recent QR code URL.
func (c *Channel) GetLastQRURL() string {
	c.lastQRMu.RLock()
	defer c.lastQRMu.RUnlock()
	return c.lastQRURL
}

// IsAuthenticated reports whether the WeChat account is currently authenticated.
func (c *Channel) IsAuthenticated() bool {
	c.lastQRMu.RLock()
	defer c.lastQRMu.RUnlock()
	return c.authenticated
}

// handleIncomingMessage processes incoming WeChat messages.
func (c *Channel) handleIncomingMessage(msg *wechatbot.IncomingMessage) {
	slog.Info("wechat: received message",
		"from", msg.UserID,
		"type", msg.Type,
		"text_len", len(msg.Text))

	// Convert to GoClaw InboundMessage
	inbound := bus.InboundMessage{
		Channel:  channels.TypeWeChat,
		SenderID: msg.UserID,
		ChatID:   msg.UserID,
		Content:  msg.Text,
		UserID:   msg.UserID,
	}

	// Handle different content types
	switch msg.Type {
	case wechatbot.ContentImage:
		if len(msg.Images) > 0 {
			inbound.Media = []bus.MediaFile{
				{
					Path:     msg.Images[0].URL,
					MimeType: "image/jpeg",
				},
			}
		}
	case wechatbot.ContentVoice:
		if len(msg.Voices) > 0 {
			// Use voice-to-text if available
			if msg.Voices[0].Text != "" {
				inbound.Content = msg.Voices[0].Text
			}
		}
	case wechatbot.ContentFile:
		if len(msg.Files) > 0 {
			inbound.Media = []bus.MediaFile{
				{
					Path:     msg.Files[0].FileName,
					Filename: msg.Files[0].FileName,
				},
			}
		}
	case wechatbot.ContentVideo:
		if len(msg.Videos) > 0 {
			inbound.Media = []bus.MediaFile{
				{
					MimeType: "video/mp4",
				},
			}
		}
	}

	// Publish to message bus
	c.Bus().PublishInbound(inbound)
}

// splitMessage splits a long message into chunks.
func splitMessage(text string, maxLen int) []string {
	if len(text) <= maxLen {
		return []string{text}
	}

	var chunks []string
	for len(text) > 0 {
		if len(text) <= maxLen {
			chunks = append(chunks, text)
			break
		}
		chunks = append(chunks, text[:maxLen])
		text = text[maxLen:]
	}
	return chunks
}

// getDataDir returns the data directory for WeChat credentials.
func getDataDir() string {
	// TODO: Use config-based data directory
	return "/tmp/goclaw/wechat"
}
