package portability

import (
	"context"
	"testing"

	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// fakeSource is a database that is not one.
type fakeSource struct {
	accounts []store.Account
	tokens   []store.Token
	creds    []store.Credential
}

func (f *fakeSource) ListAccounts(ctx context.Context) ([]store.Account, error) {
	return f.accounts, nil
}

func (f *fakeSource) ListTokens(ctx context.Context) ([]store.Token, error) {
	return f.tokens, nil
}

func (f *fakeSource) ListCredentials(ctx context.Context) ([]store.Credential, error) {
	return f.creds, nil
}

// aKey is a key that works.
func aKey(t *testing.T) secret.Key {
	t.Helper()
	return secret.Key("0123456789abcdef0123456789abcdef")
}

func TestTheExportGivesTheWholeAccount(t *testing.T) {
	key := aKey(t)
	cipher, err := key.Seal("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	cookie, err := key.Seal("_sid=abc")
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1", Name: "甲号", Email: "a@example.com",
			ProxyGroup: "g1", ProxyURL: "http://127.0.0.1:7890"}},
		tokens: []store.Token{{AccountID: "acc_1", Access: "AAA", Refresh: "RRR",
			Subject: "42"}},
		creds: []store.Credential{{AccountID: "acc_1", Password: cipher, Cookie: cookie}},
	}
	out, err := Export(context.Background(), src, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("records = %+v", out)
	}
	rec := out[0]
	if rec.Email != "a@example.com" || rec.Password != "hunter2" || rec.Cookie != "_sid=abc" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.Access != "AAA" || rec.Refresh != "RRR" || rec.Subject != "42" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.ProxyGroup != "g1" || rec.ProxyURL != "http://127.0.0.1:7890" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.AccountID != "acc_1" {
		t.Fatalf("the account id is %q", rec.AccountID)
	}
}

// 没有密钥的时候密码和 cookie 开不了：那两个字段整条不写，而不是写成
// 空串——空串会被读成「这个账号没有密码」。
func TestWithoutAKeyThePasswordAndTheCookieAreNotWritten(t *testing.T) {
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1", Email: "a@example.com"}},
		creds:    []store.Credential{{AccountID: "acc_1", Password: "cipher", Cookie: "cipher"}},
	}
	out, err := Export(context.Background(), src, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("records = %+v", out)
	}
	if out[0].Password != "" || out[0].Cookie != "" {
		t.Fatalf("record = %+v", out[0])
	}
}

// 搬家用：只导选中的那几个号。
func TestOnlyTheWantedAccountsAreExported(t *testing.T) {
	src := &fakeSource{
		accounts: []store.Account{{ID: "acc_1"}, {ID: "acc_2"}},
	}
	out, err := Export(context.Background(), src, nil, []string{"acc_2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].AccountID != "acc_2" {
		t.Fatalf("records = %+v", out)
	}
}
