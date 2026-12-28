package config

import "time"

const settingsFile = "settings.json"

// Themes selectable in the settings.
const (
	ThemeAuto  = "auto"
	ThemeDark  = "dark"
	ThemeLight = "light"
)

// Settings holds the user preferences.
type Settings struct {
	TimeoutSeconds int    `json:"timeoutSeconds"`
	HistorySize    int    `json:"historySize"`
	Theme          string `json:"theme"`
	WebhookPublic  bool   `json:"webhookPublic"` // listen on all interfaces, not only localhost
}

// DefaultSettings returns the settings used on first start.
func DefaultSettings() Settings {
	return Settings{TimeoutSeconds: 15, HistorySize: 100, Theme: ThemeAuto}
}

// Timeout returns the request timeout.
func (s Settings) Timeout() time.Duration {
	return time.Duration(s.TimeoutSeconds) * time.Second
}

// WebhookHost returns the address the webhook catcher binds to.
func (s Settings) WebhookHost() string {
	if s.WebhookPublic {
		return ""
	}
	return "127.0.0.1"
}

// LoadSettings reads the settings and replaces invalid values by their default.
func LoadSettings() (Settings, error) {
	def := DefaultSettings()
	s := def
	if err := load(settingsFile, &s); err != nil {
		return def, err
	}
	if s.TimeoutSeconds <= 0 {
		s.TimeoutSeconds = def.TimeoutSeconds
	}
	if s.HistorySize <= 0 {
		s.HistorySize = def.HistorySize
	}
	if s.Theme != ThemeDark && s.Theme != ThemeLight {
		s.Theme = ThemeAuto
	}
	return s, nil
}

// SettingsWriter snapshots s and returns a function that saves it.
func SettingsWriter(s Settings) func() error { return writer(settingsFile, s) }
