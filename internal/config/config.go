// Package config reads the service's settings from the environment.
package config

import (
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The environment variables that hold the settings.
const (
	envAdminPassword  = "MAIL_POLLER_ADMIN_PASSWORD"
	envEncryptionKey  = "MAIL_POLLER_ENCRYPTION_KEY"
	envListenAddr     = "MAIL_POLLER_LISTEN_ADDR"
	envDataPath       = "MAIL_POLLER_DATA_PATH"
	envTrustedProxies = "MAIL_POLLER_TRUSTED_PROXIES"
	envCAFile         = "MAIL_POLLER_CA_FILE"
)

const (
	defaultListenAddr = "127.0.0.1:8080"
	defaultDataPath   = "mail-poller.db"

	minPasswordLength = 12 // characters
	encryptionKeySize = 32 // bytes
)

// Config holds valid settings.
type Config struct {
	// AdminPassword signs the administrator in.
	AdminPassword Secret
	// EncryptionKey is the 32-byte key that encrypts Mailbox passwords, and that the key
	// for Bookmarks is derived from.
	EncryptionKey Secret
	// ListenAddr is the host:port the service listens on.
	ListenAddr string
	// DataPath is the SQLite file that holds all data.
	DataPath string
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed.
	TrustedProxies []netip.Prefix
	// MailAuthorities are the certificate authorities that may sign a mail server's
	// certificate: those of the system, and any the operator adds.
	MailAuthorities *x509.CertPool
}

// Secret is a value that prints and logs as a placeholder.
type Secret []byte

const redacted = "[redacted]"

// String returns a placeholder instead of the secret.
func (Secret) String() string { return redacted }

// LogValue returns a placeholder instead of the secret.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// Load reads settings through getenv, normally os.Getenv, and the file with extra
// certificate authorities. An empty value counts as not set. The error lists every invalid setting, without any secret's value.
func Load(getenv func(string) string) (Config, error) {
	var invalid []error
	check := func(err error) {
		if err != nil {
			invalid = append(invalid, err)
		}
	}

	var cfg Config
	var err error
	cfg.AdminPassword, err = adminPassword(getenv(envAdminPassword))
	check(err)
	cfg.EncryptionKey, err = encryptionKey(getenv(envEncryptionKey))
	check(err)
	cfg.ListenAddr, err = listenAddr(getenv(envListenAddr))
	check(err)
	cfg.TrustedProxies, err = trustedProxies(getenv(envTrustedProxies))
	check(err)
	cfg.MailAuthorities, err = mailAuthorities(getenv(envCAFile))
	check(err)
	cfg.DataPath = getenv(envDataPath)
	if cfg.DataPath == "" {
		cfg.DataPath = defaultDataPath
	}

	if len(invalid) > 0 {
		return Config{}, fmt.Errorf("invalid settings:\n%w", errors.Join(invalid...))
	}
	return cfg, nil
}

func adminPassword(value string) (Secret, error) {
	if value == "" {
		return nil, errors.New(envAdminPassword + " is required")
	}
	if utf8.RuneCountInString(value) < minPasswordLength {
		return nil, fmt.Errorf("%s must be at least %d characters", envAdminPassword, minPasswordLength)
	}
	return Secret(value), nil
}

func encryptionKey(value string) (Secret, error) {
	if value == "" {
		return nil, errors.New(envEncryptionKey + " is required")
	}
	// The decoding error is left out because it describes the secret's content.
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(key) != encryptionKeySize {
		return nil, fmt.Errorf("%s must be exactly %d bytes encoded as base64, "+
			"such as the output of: openssl rand -base64 %d", envEncryptionKey, encryptionKeySize, encryptionKeySize)
	}
	return key, nil
}

func listenAddr(value string) (string, error) {
	if value == "" {
		return defaultListenAddr, nil
	}
	_, port, err := net.SplitHostPort(value)
	if err == nil {
		_, err = strconv.ParseUint(port, 10, 16)
	}
	if err != nil {
		return "", fmt.Errorf("%s must be host:port, got %q", envListenAddr, value)
	}
	return value, nil
}

// mailAuthorities returns the system's certificate authorities, together with those in
// the PEM file at path when it isn't empty.
func mailAuthorities(path string) (*x509.CertPool, error) {
	authorities, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("read the system's certificate authorities: %w", err)
	}
	if path == "" {
		return authorities, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s can't be read: %w", envCAFile, err)
	}
	if !authorities.AppendCertsFromPEM(content) {
		return nil, fmt.Errorf("%s must be a file with PEM certificates, and %s has none", envCAFile, path)
	}
	return authorities, nil
}

func trustedProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		proxy, err := parseProxy(entry)
		if err != nil {
			return nil, fmt.Errorf("%s must list IP addresses or CIDR ranges, got %q", envTrustedProxies, entry)
		}
		proxies = append(proxies, proxy)
	}
	return proxies, nil
}

// parseProxy reads a CIDR range, or a single address as a range of one.
func parseProxy(entry string) (netip.Prefix, error) {
	if strings.Contains(entry, "/") {
		return netip.ParsePrefix(entry)
	}
	addr, err := netip.ParseAddr(entry)
	if err != nil {
		return netip.Prefix{}, err
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}
