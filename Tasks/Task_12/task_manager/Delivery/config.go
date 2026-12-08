package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type ReminderConfig struct {
	Interval  time.Duration
	Window    time.Duration
	Workers   int
	QueueSize int
}

func LoadReminderConfig() (ReminderConfig, error) {
	var cfg ReminderConfig
	var err error
	if cfg.Interval, err = envDuration("REMINDER_INTERVAL", 30*time.Second); err != nil {
		return cfg, err
	}
	if cfg.Window, err = envDuration("REMINDER_WINDOW", 10*time.Minute); err != nil {
		return cfg, err
	}
	if cfg.Workers, err = envPositiveInt("REMINDER_WORKERS", 3); err != nil {
		return cfg, err
	}
	if cfg.QueueSize, err = envPositiveInt("REMINDER_QUEUE_SIZE", 100); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration like 30s or 10m, got %q", key, v)
	}
	return d, nil
}

func envPositiveInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", key, v)
	}
	return n, nil
}

type RateLimitConfig struct {
	PerMinute     int
	AuthPerMinute int
}

func LoadRateLimitConfig() (RateLimitConfig, error) {
	var cfg RateLimitConfig
	var err error
	if cfg.PerMinute, err = envPositiveInt("RATE_LIMIT_PER_MINUTE", 60); err != nil {
		return cfg, err
	}
	if cfg.AuthPerMinute, err = envPositiveInt("RATE_LIMIT_AUTH_PER_MINUTE", 5); err != nil {
		return cfg, err
	}
	return cfg, nil
}

type AuthConfig struct {
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// LoadAuthConfig reads token lifetimes. Defaults: 15m access, 7 days refresh.
func LoadAuthConfig() (AuthConfig, error) {
	var cfg AuthConfig
	var err error
	if cfg.AccessTTL, err = envDuration("ACCESS_TOKEN_TTL", 15*time.Minute); err != nil {
		return cfg, err
	}
	if cfg.RefreshTTL, err = envDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour); err != nil {
		return cfg, err
	}
	return cfg, nil
}
