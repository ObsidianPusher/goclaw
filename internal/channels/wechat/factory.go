package wechat

import (
	"encoding/json"
	"fmt"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/channels"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type wechatCreds struct {
	AppID     string `json:"app_id"`
	AppSecret string `json:"app_secret"`
}

type wechatInstanceConfig struct {
	// Future: add instance-level config like allowed users, etc.
}

// Factory creates a WeChat channel from DB instance data.
func Factory(name string, creds json.RawMessage, cfg json.RawMessage,
	msgBus *bus.MessageBus, pairingSvc store.PairingStore) (channels.Channel, error) {

	var c wechatCreds
	if len(creds) > 0 {
		if err := json.Unmarshal(creds, &c); err != nil {
			return nil, fmt.Errorf("decode wechat credentials: %w", err)
		}
	}
	if c.AppID == "" {
		return nil, fmt.Errorf("wechat app_id is required")
	}
	if c.AppSecret == "" {
		return nil, fmt.Errorf("wechat app_secret is required")
	}

	var ic wechatInstanceConfig
	if len(cfg) > 0 {
		if err := json.Unmarshal(cfg, &ic); err != nil {
			return nil, fmt.Errorf("decode wechat config: %w", err)
		}
	}

	wechatCfg := config.WeChatConfig{
		Enabled:   true,
		AppID:     c.AppID,
		AppSecret: c.AppSecret,
	}

	ch, err := New(wechatCfg, msgBus, pairingSvc)
	if err != nil {
		return nil, err
	}

	return ch, nil
}
