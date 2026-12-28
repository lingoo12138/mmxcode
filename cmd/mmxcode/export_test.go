package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// aTestKey gives a key for the test.
func aTestKey(t *testing.T) secret.Key {
	t.Helper()
	key, err := secret.FromEnv(PasswordKeyEnv)
	if err != nil {
		t.Fatalf("the key: %v", err)
	}
	return key
}

// seedExportAccount gives one account with everything on it.
func seedExportAccount(t *testing.T, e *env, key secret.Key) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	if err := e.store.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "一号", Email: "one@example.com",
		Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create account: %v", err)
	}
	if err := e.store.SaveToken(ctx, store.Token{
		AccountID: "acc_1", Access: "the-access", Refresh: "the-refresh",
		Subject: "42", ExpiresAt: now.Add(time.Hour), UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save token: %v", err)
	}
	cipher, err := key.Seal("hunter2")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := e.store.SetPassword(ctx, "acc_1", cipher, now); err != nil {
		t.Fatalf("set password: %v", err)
	}
	cookie, err := key.Seal("_sid=abc")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := e.store.SetCookie(ctx, "acc_1", cookie, now); err != nil {
		t.Fatalf("set cookie: %v", err)
	}
}

// 导出的那份文件丢回导入的框里，还是那些账号。
func TestTheExportWritesTheWholeAccount(t *testing.T) {
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	recs, bad := portability.Parse(strings.NewReader(string(raw)))
	if len(bad) != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(recs) != 1 {
		t.Fatalf("got %d records", len(recs))
	}
	if recs[0].Email != "one@example.com" {
		t.Fatalf("email = %q", recs[0].Email)
	}
	if recs[0].Password != "hunter2" {
		t.Fatalf("password = %q", recs[0].Password)
	}
	if recs[0].Cookie != "_sid=abc" {
		t.Fatalf("cookie = %q", recs[0].Cookie)
	}
	if recs[0].Access != "the-access" || recs[0].Refresh != "the-refresh" {
		t.Fatalf("record = %+v", recs[0])
	}
}

// 没有密钥的时候密码和 cookie 不写进去：写一份看着齐全、其实登不进去的
// 文件，比不写更坏。
func TestTheExportWithoutAKeyKeepsTheSecretsOut(t *testing.T) {
	// 先有密钥：账号是拿它加密存进去的。
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))
	// 密钥没了：库里的密文开不了，导出的一份就不该有那两样。
	t.Setenv(PasswordKeyEnv, "")

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "hunter2") || strings.Contains(string(raw), "_sid=abc") {
		t.Fatalf("the file has the secrets in it: %s", raw)
	}
	if !strings.Contains(string(raw), "one@example.com") {
		t.Fatalf("the file has no account in it: %s", raw)
	}
}

// 只导选中的那几个。
func TestTheExportOnlyTakesTheWantedAccounts(t *testing.T) {
	t.Setenv(PasswordKeyEnv, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	e := testEnv(t)
	seedExportAccount(t, e, aTestKey(t))
	ctx := context.Background()
	now := time.Now()
	if err := e.store.CreateAccount(ctx, store.Account{
		ID: "acc_2", Name: "二号", Email: "two@example.com",
		Status: store.StatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("create account: %v", err)
	}

	path := filepath.Join(t.TempDir(), "out.jsonl")
	cmd := newAccountsExportCmd(e)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--file", path, "--ids", "acc_2"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("accounts export: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "one@example.com") {
		t.Fatalf("the file has the other account in it: %s", raw)
	}
	if !strings.Contains(string(raw), "two@example.com") {
		t.Fatalf("the file has not the wanted account in it: %s", raw)
	}
}
