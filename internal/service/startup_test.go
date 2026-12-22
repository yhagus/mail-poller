package service_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartRefusesInvalidSettings(t *testing.T) {
	t.Parallel()
	notPEM := filepath.Join(t.TempDir(), "authority.pem")
	if err := os.WriteFile(notPEM, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"missing password":            {map[string]string{"MAIL_POLLER_ADMIN_PASSWORD": ""}, "MAIL_POLLER_ADMIN_PASSWORD is required"},
		"short password":              {map[string]string{"MAIL_POLLER_ADMIN_PASSWORD": "elevenchars"}, "MAIL_POLLER_ADMIN_PASSWORD must be at least 12 characters"},
		"missing encryption key":      {map[string]string{"MAIL_POLLER_ENCRYPTION_KEY": ""}, "MAIL_POLLER_ENCRYPTION_KEY is required"},
		"short encryption key":        {map[string]string{"MAIL_POLLER_ENCRYPTION_KEY": "c2hvcnQta2V5"}, "MAIL_POLLER_ENCRYPTION_KEY must be"},
		"encryption key not base64":   {map[string]string{"MAIL_POLLER_ENCRYPTION_KEY": "not base64!"}, "MAIL_POLLER_ENCRYPTION_KEY must be"},
		"listen address without port": {map[string]string{"MAIL_POLLER_LISTEN_ADDR": "127.0.0.1"}, "MAIL_POLLER_LISTEN_ADDR"},
		"listen port out of range":    {map[string]string{"MAIL_POLLER_LISTEN_ADDR": "127.0.0.1:70000"}, "MAIL_POLLER_LISTEN_ADDR"},
		"proxy not an address":        {map[string]string{"MAIL_POLLER_TRUSTED_PROXIES": "192.0.2.1, proxy.example.com"}, `"proxy.example.com"`},
		"authority file missing":      {map[string]string{"MAIL_POLLER_CA_FILE": filepath.Join(t.TempDir(), "missing.pem")}, "MAIL_POLLER_CA_FILE"},
		"authority file without one":  {map[string]string{"MAIL_POLLER_CA_FILE": notPEM}, "MAIL_POLLER_CA_FILE"},
		"data folder missing":         {map[string]string{"MAIL_POLLER_DATA_PATH": filepath.Join(t.TempDir(), "missing", "mail-poller.db")}, "missing"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := startError(t, tt.env); !strings.Contains(got, tt.want) {
				t.Errorf("startup error = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestStartReportsAllInvalidSettingsWithoutSecrets(t *testing.T) {
	t.Parallel()
	const password, key = "tooshort", "bm90LTMyLWJ5dGVz"
	got := startError(t, map[string]string{
		"MAIL_POLLER_ADMIN_PASSWORD":  password,
		"MAIL_POLLER_ENCRYPTION_KEY":  key,
		"MAIL_POLLER_LISTEN_ADDR":     "nowhere",
		"MAIL_POLLER_TRUSTED_PROXIES": "nobody",
	})
	for _, want := range []string{
		"MAIL_POLLER_ADMIN_PASSWORD",
		"MAIL_POLLER_ENCRYPTION_KEY",
		"MAIL_POLLER_LISTEN_ADDR",
		"MAIL_POLLER_TRUSTED_PROXIES",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("startup error = %q, want it to name %s", got, want)
		}
	}
	for _, secret := range []string{password, key} {
		if strings.Contains(got, secret) {
			t.Errorf("startup error = %q, must not contain the secret %q", got, secret)
		}
	}
}

func TestStartRefusesEncryptionKeyOfWrongSize(t *testing.T) {
	t.Parallel()
	for _, size := range []int{16, 24, 31, 33, 64} {
		t.Run(fmt.Sprintf("%d bytes", size), func(t *testing.T) {
			t.Parallel()
			key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), size))
			got := startError(t, map[string]string{"MAIL_POLLER_ENCRYPTION_KEY": key})
			if want := "MAIL_POLLER_ENCRYPTION_KEY must be exactly 32 bytes"; !strings.Contains(got, want) {
				t.Errorf("startup error = %q, want it to contain %q", got, want)
			}
		})
	}
}

func TestListensOnLocalhostByDefault(t *testing.T) {
	t.Parallel()
	const defaultAddr = "127.0.0.1:8080"
	env := testEnv(filepath.Join(t.TempDir(), "mail-poller.db"), map[string]string{"MAIL_POLLER_LISTEN_ADDR": ""})

	running, err := startWithEnv(t, env, systemOptions(t))
	if err != nil {
		// Another program has the port. The error still names the address tried.
		if !strings.Contains(err.Error(), defaultAddr) {
			t.Errorf("startup error = %q, want it to name %s", err, defaultAddr)
		}
		return
	}
	if got := running.Addr(); got != defaultAddr {
		t.Errorf("Addr() = %q, want %q", got, defaultAddr)
	}
	if err := running.Shutdown(t.Context()); err != nil {
		t.Errorf("stop service: %v", err)
	}
}
