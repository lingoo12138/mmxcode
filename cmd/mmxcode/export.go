package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/secret"
)

// newAccountsExportCmd makes the command that writes the accounts out.
//
// 导出的那一份是明文：邮箱、密码、cookie、令牌都在里面。它就是一把能登
// 进去的钥匙，得放在只有自己能读的地方。
func newAccountsExportCmd(e *env) *cobra.Command {
	var (
		file string
		ids  string
	)
	cmd := &cobra.Command{
		Use:   "export",
		Short: "导出账号",
		Long: "把账号导出成一份 JSON Lines 文件（每行一个账号）。\n\n" +
			"文件里是明文的邮箱、密码、cookie 和令牌：它就是一份能登进去的东西，\n" +
			"跟钥匙放在一起，别往上传。\n\n" +
			"没有 " + PasswordKeyEnv + " 的话，密码和 cookie 不会写进去：库里存\n" +
			"的是密文，没有密钥就开不了。",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			key, err := exportKey()
			if err != nil {
				return err
			}
			recs, err := portability.Export(ctx, e.store, key, exportIDs(ids))
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if file != "" {
				f, err := os.Create(file)
				if err != nil {
					return err
				}
				defer f.Close()
				w = f
			}
			if err := portability.Write(w, recs); err != nil {
				return err
			}
			// 那几句话写在错的地方：导出的内容是往标准输出或者文件里去的，
			// 说明写在错的地方才不弄脏文件。
			fmt.Fprintf(cmd.ErrOrStderr(), "导出了 %d 个账号。\n", len(recs))
			// 提醒也跟着走 stderr：导出到标准输出的时候，那句话要是混在
			// 管道里，下一个命令会把它当成账号。
			fmt.Fprintln(cmd.ErrOrStderr(),
				"这个文件里有密码、cookie 和令牌，等一串钥匙。收好它。")
			if n := countWithoutSecrets(recs); n > 0 {
				if strings.TrimSpace(os.Getenv(PasswordKeyEnv)) == "" {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"%d 个账号没有密码和 cookie（没有密钥，库里的密文开不了）。\n", n)
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"%d 个账号没有密码和 cookie。\n", n)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "写到哪个文件（不给就写到标准输出）")
	cmd.Flags().StringVar(&ids, "ids", "", "只导这些账号（ID 用逗号隔开）")
	return cmd
}

// exportKey gives the key the stored secrets are encrypted with.
//
// 没有密钥不是错：账号还在，只是密码和 cookie 开不了。这种时候导出会说
// 清楚哪几个账号少了那两样，而不是导出一份看着齐全、其实登不进去的文件。
func exportKey() (secret.Key, error) {
	if strings.TrimSpace(os.Getenv(PasswordKeyEnv)) == "" {
		return nil, nil
	}
	return secret.FromEnv(PasswordKeyEnv)
}

// exportIDs splits the ids of the accounts to export.
func exportIDs(text string) []string {
	var out []string
	for _, part := range strings.Split(text, ",") {
		if id := strings.TrimSpace(part); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// countWithoutSecrets counts the accounts that have no password and no
// cookie in the export.
//
// 这两个字段整条不写的时候（没有密钥，密文开不了），导出的一份看着齐
// 全、其实登不进去。这件事得说出来。
func countWithoutSecrets(recs []portability.Record) int {
	n := 0
	for _, rec := range recs {
		if rec.Password == "" && rec.Cookie == "" {
			n++
		}
	}
	return n
}
