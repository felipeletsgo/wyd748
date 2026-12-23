// Package payments sells Donate through a hosted checkout
// (DOCS/protocol/donate-payments.md). It runs in its own process, which holds
// the provider key and has no access to accounts.
package payments

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"wydgo/internal/model"
)

// Package is one offer. Amount uses the smallest currency unit.
type Package struct {
	ID     string `json:"id"`
	Donate int32  `json:"donate"`
	Amount int64  `json:"amount"`
}

type Catalog struct {
	Version  int       `json:"version"`
	Currency string    `json:"currency"`
	Packages []Package `json:"packages"`
}

const (
	maximumPackages = 20
	maximumAmount   = 1_000_000_00
)

var (
	packageID    = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	currencyCode = regexp.MustCompile(`^[a-z]{3}$`)
	accountName  = regexp.MustCompile(`^[a-z0-9]{1,12}$`)
)

func (c Catalog) Find(id string) (Package, bool) {
	for _, offer := range c.Packages {
		if offer.ID == id {
			return offer, true
		}
	}
	return Package{}, false
}

func ParseCatalog(raw []byte) (Catalog, error) {
	var catalog Catalog
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&catalog); err != nil {
		return Catalog{}, fmt.Errorf("payments: package file: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return Catalog{}, errors.New("payments: package file has extra content")
	}
	if catalog.Version != 1 || !currencyCode.MatchString(catalog.Currency) ||
		len(catalog.Packages) == 0 || len(catalog.Packages) > maximumPackages {
		return Catalog{}, errors.New("payments: package file needs version 1, a currency and 1 to 20 packages")
	}
	seen := make(map[string]bool)
	for _, offer := range catalog.Packages {
		if !packageID.MatchString(offer.ID) || seen[offer.ID] {
			return Catalog{}, fmt.Errorf("payments: invalid or repeated package %q", offer.ID)
		}
		seen[offer.ID] = true
		if offer.Donate <= 0 || uint32(offer.Donate) > model.MaxDonateBalance || offer.Amount <= 0 || offer.Amount > maximumAmount {
			return Catalog{}, fmt.Errorf("payments: package %q has an invalid Donate or price", offer.ID)
		}
	}
	return catalog, nil
}

// Config holds the values that the operator supplies. An error never shows a
// secret.
type Config struct {
	DatabaseURL   string
	Key           string
	WebhookSecret string
	Live          bool
	TestAccounts  map[string]bool
	Origin        string
	Catalog       Catalog
}

func LoadConfig(getenv func(string) string, origin, packagesPath string) (Config, error) {
	cfg := Config{DatabaseURL: getenv("WYD_PAYMENT_DATABASE_URL"), Key: getenv("WYD_STRIPE_KEY"),
		WebhookSecret: getenv("WYD_STRIPE_WEBHOOK_SECRET"), Origin: origin, TestAccounts: make(map[string]bool)}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("payments: WYD_PAYMENT_DATABASE_URL is required")
	}
	mode := getenv("WYD_PAYMENT_MODE")
	if mode != "test" && mode != "live" {
		return Config{}, errors.New("payments: WYD_PAYMENT_MODE must be test or live")
	}
	cfg.Live = mode == "live"
	// The owner shares one provider key between projects. A restricted key is
	// safer, but a secret key also works.
	if suffix := "k_" + mode + "_"; len(cfg.Key) < 20 || cfg.Key[0] != 'r' && cfg.Key[0] != 's' || !strings.HasPrefix(cfg.Key[1:], suffix) {
		return Config{}, fmt.Errorf("payments: WYD_STRIPE_KEY must start with r%s or s%s", suffix, suffix)
	}
	// Without a webhook of its own, the schedule finds every payment.
	if cfg.WebhookSecret != "" && (!strings.HasPrefix(cfg.WebhookSecret, "whsec_") || len(cfg.WebhookSecret) < 20) {
		return Config{}, errors.New("payments: WYD_STRIPE_WEBHOOK_SECRET must be empty or start with whsec_")
	}
	for _, name := range strings.Split(getenv("WYD_PAYMENT_TEST_ACCOUNTS"), ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name == "" {
			continue
		}
		if !accountName.MatchString(name) {
			return Config{}, errors.New("payments: WYD_PAYMENT_TEST_ACCOUNTS has an invalid account name")
		}
		cfg.TestAccounts[name] = true
	}
	// Everybody knows the test cards. Without a list they would give Donate to all.
	if !cfg.Live && len(cfg.TestAccounts) == 0 {
		return Config{}, errors.New("payments: test mode requires WYD_PAYMENT_TEST_ACCOUNTS")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || origin != "https://"+u.Host {
		return Config{}, errors.New("payments: an exact HTTPS origin is required")
	}
	raw, err := os.ReadFile(packagesPath)
	if err != nil {
		return Config{}, errors.New("payments: the package file is not readable")
	}
	cfg.Catalog, err = ParseCatalog(raw)
	return cfg, err
}
