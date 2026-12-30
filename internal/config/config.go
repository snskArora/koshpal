package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
)

type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	LoginGroups  []string
	AdminGroups  []string
}

type Config struct {
	Listen      string
	DataDir     string
	DatabaseURL string
	LogLevel    slog.Level
	PublicURL   string
	SecretKey   string
	OIDC        OIDC
	LookupURL   string
	LookupKey   string
	DevUser     string
}

func FromEnv() (Config, error) {
	c := Config{
		Listen:      env("KOSHPAL_LISTEN", ":8080"),
		DataDir:     env("KOSHPAL_DATA_DIR", "./data"),
		DatabaseURL: os.Getenv("KOSHPAL_DATABASE_URL"),
		PublicURL:   env("KOSHPAL_PUBLIC_URL", ""),
		SecretKey:   env("KOSHPAL_SECRET_KEY", ""),
		LookupURL:   env("KOSHPAL_LOOKUP_URL", ""),
		LookupKey:   env("KOSHPAL_LOOKUP_KEY", ""),
		DevUser:     env("KOSHPAL_DEV_USER", ""),
		OIDC: OIDC{
			Issuer:       env("KOSHPAL_OIDC_ISSUER", ""),
			ClientID:     env("KOSHPAL_OIDC_CLIENT_ID", ""),
			ClientSecret: env("KOSHPAL_OIDC_CLIENT_SECRET", ""),
			LoginGroups:  list("KOSHPAL_OIDC_LOGIN_GROUPS"),
			AdminGroups:  list("KOSHPAL_OIDC_ADMIN_GROUPS"),
		},
	}
	if err := c.LogLevel.UnmarshalText([]byte(env("KOSHPAL_LOG_LEVEL", "info"))); err != nil {
		return c, fmt.Errorf("KOSHPAL_LOG_LEVEL: %w", err)
	}
	if (c.OIDC.Issuer == "") == (c.DevUser == "") {
		return c, errors.New("set exactly one of KOSHPAL_OIDC_ISSUER and KOSHPAL_DEV_USER")
	}
	if c.OIDC.Issuer == "" {
		return c, nil
	}

	var errs []error
	if (c.LookupURL == "") != (c.LookupKey == "") {
		errs = append(errs, errors.New("KOSHPAL_LOOKUP_URL and KOSHPAL_LOOKUP_KEY go together"))
	}
	for key, v := range map[string]string{
		"KOSHPAL_PUBLIC_URL":         c.PublicURL,
		"KOSHPAL_SECRET_KEY":         c.SecretKey,
		"KOSHPAL_OIDC_CLIENT_ID":     c.OIDC.ClientID,
		"KOSHPAL_OIDC_CLIENT_SECRET": c.OIDC.ClientSecret,
		"KOSHPAL_OIDC_LOGIN_GROUPS":  strings.Join(c.OIDC.LoginGroups, ","),
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required with KOSHPAL_OIDC_ISSUER", key))
		}
	}
	u, err := url.Parse(c.PublicURL)
	if c.PublicURL != "" && (err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "") {
		errs = append(errs, errors.New("KOSHPAL_PUBLIC_URL must look like https://host"))
	}
	c.PublicURL = strings.TrimSuffix(c.PublicURL, "/")
	return c, errors.Join(errs...)
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func list(key string) []string {
	var out []string
	for v := range strings.SplitSeq(os.Getenv(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
