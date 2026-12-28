package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// 老库里没有 cookie 那一列：打开的时候要给它补上。
func TestTheCookieColumnIsGivenToAnOldFile(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")

	// 先做一个新库，再把那一列去掉、把版本写回九，就像上一个版本存下的那样。
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	makeAccount(t, s, "acc_01")
	if _, err := s.db.ExecContext(ctx, "ALTER TABLE accounts DROP COLUMN cookie"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA user_version = 9"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// 再打开就该被补上。
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if err := s2.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s2.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Fatalf("the file is at version %d, want %d", version, schemaVersion)
	}
	cols, err := columnsOf(ctx, s2.db, "accounts")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cols["cookie"]; !ok {
		t.Fatal("the file did not get the cookie column")
	}
	// 原来那些账号的 cookie 是空的：一个不是批量导入进来的账号没有
	// cookie，说它有就等于说它有一个不存在的 cookie。
	cipher, err := s2.Cookie(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "" {
		t.Fatalf("the cookie is %q, want it empty", cipher)
	}
}

func TestTheCookieIsWrittenAndReadBack(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")

	if err := s.SetCookie(ctx, "acc_01", "cipher", time.Now()); err != nil {
		t.Fatal(err)
	}
	cipher, err := s.Cookie(ctx, "acc_01")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "cipher" {
		t.Fatalf("the cookie is %q", cipher)
	}
}

func TestAnAccountThatIsNotThereHasNoCookie(t *testing.T) {
	s := openTest(t)
	cipher, err := s.Cookie(context.Background(), "acc_nope")
	if err != nil {
		t.Fatal(err)
	}
	if cipher != "" {
		t.Fatalf("the cookie is %q, want it empty", cipher)
	}
}

// 导出要一次拿完所有账号的凭据：一个账号查一次是几千次数据库往返。
func TestTheCredentialsAreListedAtOnce(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")
	makeAccount(t, s, "acc_02")
	if err := s.SetPassword(ctx, "acc_01", "pw1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_01", "ck1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_02", "ck2", time.Now()); err != nil {
		t.Fatal(err)
	}

	creds, err := s.ListCredentials(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 2 {
		t.Fatalf("creds = %+v", creds)
	}
	if creds[0].AccountID != "acc_01" || creds[0].Password != "pw1" || creds[0].Cookie != "ck1" {
		t.Fatalf("creds = %+v", creds[0])
	}
	if creds[1].AccountID != "acc_02" || creds[1].Password != "" || creds[1].Cookie != "ck2" {
		t.Fatalf("creds = %+v", creds[1])
	}
}

func TestTheTokensAreListedAtOnce(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	makeAccount(t, s, "acc_01")
	if err := s.SaveToken(ctx, Token{
		AccountID: "acc_01", Access: "AAA", Refresh: "RRR",
		ExpiresAt: time.Unix(1763000000, 0), Subject: "42", UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	tokens, err := s.ListTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 1 {
		t.Fatalf("tokens = %+v", tokens)
	}
	if tokens[0].Access != "AAA" || tokens[0].Refresh != "RRR" || tokens[0].Subject != "42" {
		t.Fatalf("token = %+v", tokens[0])
	}
}
