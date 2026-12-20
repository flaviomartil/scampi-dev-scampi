// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupSecretsEnv isolates the secrets commands in a temp HOME/XDG dir
// and runs `secrets init`, returning the store path the caller tests
// should pass via --file. Each test gets a fresh keypair.
func setupSecretsEnv(t *testing.T) (secretsFile string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SCAMPI_AGE_KEY", "")
	t.Setenv("SCAMPI_AGE_KEY_FILE", "")
	t.Setenv("SCAMPI_SECRETS_FILE", "")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 0 {
		t.Fatalf("secrets init exit = %d (err=%v), want 0", code, err)
	}
	return filepath.Join(dir, "secrets.age.json")
}

func setSecret(t *testing.T, file, key, value string) {
	t.Helper()
	_, _, code, err := runRoot(t, "--ascii", "secrets", "set", "--file", file, key, value)
	if code != 0 {
		t.Fatalf("secrets set %s exit = %d (err=%v), want 0", key, code, err)
	}
}

func Test_SecretsInit_CreatesKeyFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("SCAMPI_AGE_KEY", "")
	t.Setenv("SCAMPI_AGE_KEY_FILE", "")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 0 {
		t.Fatalf("secrets init exit = %d (err=%v), want 0; output:\n%s", code, err, out)
	}
	keyPath := filepath.Join(dir, "config", "scampi", "age.key")
	info, serr := os.Stat(keyPath)
	if serr != nil {
		t.Fatalf("key file %s: %v", keyPath, serr)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode = %v, want 0600", info.Mode().Perm())
	}
	if !strings.Contains(out, "age1") {
		t.Errorf("secrets init should print the recipient, got:\n%s", out)
	}
}

func Test_SecretsInit_RejectsExistingKey(t *testing.T) {
	setupSecretsEnv(t)

	_, _, code, err := runRoot(t, "--ascii", "secrets", "init")
	if code != 1 {
		t.Errorf("second secrets init exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second secrets init error = %v, want already-exists notice", err)
	}
}

func Test_SecretsSet_SetsEncryptedValue(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cr3t-value") {
		t.Errorf("store file leaks plaintext: %s", raw)
	}
	if !strings.Contains(string(raw), "AGE[") {
		t.Errorf("store file should hold an AGE[...] value, got: %s", raw)
	}
}

func Test_SecretsSet_RejectsEmptyValue(t *testing.T) {
	file := setupSecretsEnv(t)

	_, _, code, _ := runRoot(t, "--ascii", "secrets", "set", "--file", file, "api_key", "")
	if code != 1 {
		t.Errorf("secrets set with empty value exit = %d, want 1", code)
	}
}

func Test_SecretsGet_ReturnsStoredValue(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets get exit = %d (err=%v), want 0", code, err)
	}
	if out != "s3cr3t-value" {
		t.Errorf("secrets get = %q, want %q", out, "s3cr3t-value")
	}
}

func Test_SecretsGet_ReportsMissingKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "present", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "absent")
	if code != 1 {
		t.Errorf("secrets get absent key exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("secrets get error = %v, want not-found notice", err)
	}
}

func Test_SecretsList_ShowsSortedKeys(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "zeta", "1")
	setSecret(t, file, "alpha", "2")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "list", "--file", file)
	if code != 0 {
		t.Fatalf("secrets list exit = %d (err=%v), want 0", code, err)
	}
	if !strings.Contains(out, "alpha") || !strings.Contains(out, "zeta") {
		t.Errorf("secrets list missing keys, got:\n%s", out)
	}
	if strings.Index(out, "alpha") > strings.Index(out, "zeta") {
		t.Errorf("secrets list not sorted, got:\n%s", out)
	}
}

func Test_SecretsInfo_CountsRecipients(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "v")

	out, _, code, err := runRoot(t, "--ascii", "secrets", "info", "--file", file)
	if code != 0 {
		t.Fatalf("secrets info exit = %d (err=%v), want 0", code, err)
	}
	if !strings.Contains(out, "api_key") || !strings.Contains(out, "1 recipient(s)") {
		t.Errorf("secrets info = %q, want key with 1 recipient", out)
	}
}

func Test_SecretsPubkey_ShowsPublicKey(t *testing.T) {
	setupSecretsEnv(t)

	out, _, code, err := runRoot(t, "--ascii", "secrets", "pubkey")
	if code != 0 {
		t.Fatalf("secrets pubkey exit = %d (err=%v), want 0", code, err)
	}
	if !strings.HasPrefix(strings.TrimSpace(out), "age1") {
		t.Errorf("secrets pubkey = %q, want age1... recipient", out)
	}
}

func Test_SecretsDel_RemovesKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "del", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets del exit = %d (err=%v), want 0", code, err)
	}

	out, _, code, _ := runRoot(t, "--ascii", "secrets", "list", "--file", file)
	if code != 0 {
		t.Fatalf("secrets list after del exit = %d, want 0", code)
	}
	if strings.Contains(out, "api_key") {
		t.Errorf("deleted key still listed, got:\n%s", out)
	}
}

func Test_SecretsDel_ReportsMissingKey(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "present", "v")

	_, _, code, err := runRoot(t, "--ascii", "secrets", "del", "--file", file, "absent")
	if code != 1 {
		t.Errorf("secrets del absent key exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("secrets del error = %v, want not-found notice", err)
	}
}

func Test_SecretsList_ReportsMissingFile(t *testing.T) {
	setupSecretsEnv(t)
	// No --file, no $SCAMPI_SECRETS_FILE (cleared by setup) and no
	// discoverable store in an empty working directory.
	t.Chdir(t.TempDir())

	_, _, code, err := runRoot(t, "--ascii", "secrets", "list")
	if code != 1 {
		t.Errorf("secrets list without a store exit = %d, want 1", code)
	}
	if err == nil || !strings.Contains(err.Error(), "no secrets file") {
		t.Errorf("secrets list error = %v, want no-secrets-file hint", err)
	}
}

func Test_SecretsRecrypt_RespectsExplicitRecipient(t *testing.T) {
	file := setupSecretsEnv(t)
	setSecret(t, file, "api_key", "s3cr3t-value")

	pubOut, _, code, err := runRoot(t, "--ascii", "secrets", "pubkey")
	if code != 0 {
		t.Fatalf("secrets pubkey exit = %d (err=%v), want 0", code, err)
	}
	pub := strings.TrimSpace(pubOut)

	_, _, code, err = runRoot(t, "--ascii", "secrets", "recrypt", "--file", file, "--recipient", pub)
	if code != 0 {
		t.Fatalf("secrets recrypt exit = %d (err=%v), want 0", code, err)
	}

	out, _, code, err := runRoot(t, "--ascii", "secrets", "get", "--file", file, "api_key")
	if code != 0 {
		t.Fatalf("secrets get after recrypt exit = %d (err=%v), want 0", code, err)
	}
	if out != "s3cr3t-value" {
		t.Errorf("value after recrypt = %q, want %q", out, "s3cr3t-value")
	}
}

func Test_CountRecipients_ReturnsZeroForPlaintext(t *testing.T) {
	if got := countRecipients("not-encrypted"); got != 0 {
		t.Errorf("countRecipients(plaintext) = %d, want 0", got)
	}
	if got := countRecipients("AGE[!!!not-base64!!!]"); got != 0 {
		t.Errorf("countRecipients(garbage) = %d, want 0", got)
	}
}

func Test_SortedKeys_SortsMapKeys(t *testing.T) {
	got := sortedKeys(map[string]string{"zeta": "1", "alpha": "2", "mid": "3"})
	want := []string{"alpha", "mid", "zeta"}
	if len(got) != len(want) {
		t.Fatalf("sortedKeys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sortedKeys[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := sortedKeys(map[string]string{}); len(got) != 0 {
		t.Errorf("sortedKeys(empty) = %v, want empty", got)
	}
}

func Test_Store_ReturnsWrittenEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.json")

	if err := writeStore(path, map[string]string{"k": "v"}); err != nil {
		t.Fatalf("writeStore: %v", err)
	}
	got, err := readStore(path)
	if err != nil {
		t.Fatalf("readStore: %v", err)
	}
	if got["k"] != "v" {
		t.Errorf("readStore = %v, want k=v", got)
	}

	if _, err := readStore(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("readStore(missing): want error, got nil")
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readStore(bad); err == nil {
		t.Error("readStore(invalid json): want error, got nil")
	}
}
