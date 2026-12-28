package portability

import (
	"context"
	"fmt"

	"github.com/lingoo12138/mmxcode/internal/secret"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// Source is where the accounts come from.
//
// It is an interface so that the export can be tested without a
// database.
type Source interface {
	// ListAccounts gives every account.
	ListAccounts(ctx context.Context) ([]store.Account, error)
	// ListTokens gives every token.
	ListTokens(ctx context.Context) ([]store.Token, error)
	// ListCredentials gives every account's password and cookie.
	ListCredentials(ctx context.Context) ([]store.Credential, error)
}

// Export gives the accounts of the source as records.
//
// The ids pick which accounts: none means all of them.
//
// 密码和 cookie 是明文：用密钥把密文解开。这一份文件就是这个账号的全
// 部身家——它要放在只有自己能读的地方。
//
// 解不开的那两个字段整条不写：写一个空串上去，读的人会以为这个账号真
// 的没有密码。
func Export(ctx context.Context, src Source, key secret.Key, ids []string) ([]Record, error) {
	accounts, err := src.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	tokens, err := src.ListTokens(ctx)
	if err != nil {
		return nil, err
	}
	creds, err := src.ListCredentials(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			want[id] = true
		}
	}
	tokBy := map[string]store.Token{}
	for _, t := range tokens {
		tokBy[t.AccountID] = t
	}
	credBy := map[string]store.Credential{}
	for _, c := range creds {
		credBy[c.AccountID] = c
	}
	var out []Record
	for _, acc := range accounts {
		if len(want) > 0 && !want[acc.ID] {
			continue
		}
		rec := Record{
			AccountID:  acc.ID,
			Email:      acc.Email,
			Name:       acc.Name,
			ProxyGroup: acc.ProxyGroup,
			ProxyURL:   acc.ProxyURL,
		}
		if tok, ok := tokBy[acc.ID]; ok {
			rec.Access = tok.Access
			rec.Refresh = tok.Refresh
			rec.ExpiresAt = tok.ExpiresAt
			rec.Subject = tok.Subject
		}
		cred := credBy[acc.ID]
		password, err := openText(key, cred.Password)
		if err != nil {
			return nil, fmt.Errorf("the password of the account %s cannot be opened: %w", acc.ID, err)
		}
		cookie, err := openText(key, cred.Cookie)
		if err != nil {
			return nil, fmt.Errorf("the cookie of the account %s cannot be opened: %w", acc.ID, err)
		}
		rec.Password = password
		rec.Cookie = cookie
		out = append(out, rec)
	}
	return out, nil
}

// openText gives the plain text of a cipher.
//
// 没有密钥的时候给的是空的：存着的密文开不了。开着空密文只会得到一个
// 错，那错说的是「密文坏了」，而真相是「没有密钥」。
func openText(key secret.Key, cipher string) (string, error) {
	if cipher == "" {
		return "", nil
	}
	if len(key) == 0 {
		return "", nil
	}
	return key.Open(cipher)
}
