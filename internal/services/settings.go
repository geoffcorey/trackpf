package services

import (
	"context"
	"regexp"
	"strconv"

	"trackpf/internal/db"
	"trackpf/internal/db/gen"
)

// Settings are the user's app preferences.
type Settings struct {
	BaseCurrency           string `json:"baseCurrency"`           // ISO 4217; all portfolios are valued in it
	RefreshIntervalSeconds int    `json:"refreshIntervalSeconds"` // quote polling interval
	Theme                  string `json:"theme"`                  // "dark" | "light" | "system"
}

// DefaultSettings apply until the user changes them.
var DefaultSettings = Settings{BaseCurrency: "USD", RefreshIntervalSeconds: 5, Theme: "dark"}

const (
	keyBaseCurrency    = "base_currency"
	keyRefreshInterval = "refresh_interval_seconds"
	keyTheme           = "theme"

	MinRefreshIntervalSeconds = 2
	MaxRefreshIntervalSeconds = 300
)

// CommonCurrencies are offered first in the UI; any ISO 4217 code is accepted.
var CommonCurrencies = []string{
	"USD", "EUR", "GBP", "JPY", "CAD", "AUD", "CHF", "CNY", "HKD", "SGD",
	"SEK", "NOK", "DKK", "NZD", "INR", "KRW", "BRL", "MXN", "ZAR",
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// SettingsService reads and writes app settings.
type SettingsService struct {
	db     *db.DB
	notify Notifier
}

func NewSettingsService(d *db.DB, n Notifier) *SettingsService {
	return &SettingsService{db: d, notify: n}
}

// Get returns current settings, with defaults for anything unset.
func (s *SettingsService) Get(ctx context.Context) (Settings, error) {
	rows, err := s.db.ListSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := DefaultSettings
	for _, r := range rows {
		switch r.Key {
		case keyBaseCurrency:
			if currencyRe.MatchString(r.Value) {
				out.BaseCurrency = r.Value
			}
		case keyRefreshInterval:
			if n, err := strconv.Atoi(r.Value); err == nil && n >= MinRefreshIntervalSeconds && n <= MaxRefreshIntervalSeconds {
				out.RefreshIntervalSeconds = n
			}
		case keyTheme:
			if validTheme(r.Value) {
				out.Theme = r.Value
			}
		}
	}
	return out, nil
}

// Update validates and saves all settings, returning the saved values.
func (s *SettingsService) Update(ctx context.Context, in Settings) (Settings, error) {
	if !currencyRe.MatchString(in.BaseCurrency) {
		return Settings{}, invalid("base currency must be a 3-letter ISO code like USD, got %q", in.BaseCurrency)
	}
	if in.RefreshIntervalSeconds < MinRefreshIntervalSeconds || in.RefreshIntervalSeconds > MaxRefreshIntervalSeconds {
		return Settings{}, invalid("refresh interval must be between %d and %d seconds", MinRefreshIntervalSeconds, MaxRefreshIntervalSeconds)
	}
	if !validTheme(in.Theme) {
		return Settings{}, invalid("theme must be dark, light, or system")
	}
	err := inTx(ctx, s.db, func(q *gen.Queries) error {
		for k, v := range map[string]string{
			keyBaseCurrency:    in.BaseCurrency,
			keyRefreshInterval: strconv.Itoa(in.RefreshIntervalSeconds),
			keyTheme:           in.Theme,
		} {
			if err := q.SetSetting(ctx, gen.SetSettingParams{Key: k, Value: v}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	s.notify.notify(ChangeSettings)
	return in, nil
}

// Currencies lists commonly used currency codes for the settings picker.
func (s *SettingsService) Currencies() []string { return CommonCurrencies }

func validTheme(t string) bool { return t == "dark" || t == "light" || t == "system" }
