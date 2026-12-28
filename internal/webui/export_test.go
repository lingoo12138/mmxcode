package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lingoo12138/mmxcode/internal/portability"
	"github.com/lingoo12138/mmxcode/internal/provision"
	"github.com/lingoo12138/mmxcode/internal/store"
)

// 导出的那份是一个文件，浏览器会把它存下来。
func TestTheAccountsExportGivesAFile(t *testing.T) {
	w, _ := newTestWebUI(t)
	w.Export = func(ctx context.Context, ids []string) ([]portability.Record, error) {
		return []portability.Record{
			{Email: "one@example.com", Password: "hunter2", Cookie: "_sid=abc"},
		}, nil
	}
	req := httptest.NewRequest(http.MethodGet, "/api/accounts/export", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "ndjson") {
		t.Fatalf("content type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "mmxcode-accounts.jsonl") {
		t.Fatalf("content disposition = %q", cd)
	}
	recs, bad := portability.Parse(strings.NewReader(rec.Body.String()))
	if len(bad) != 0 {
		t.Fatalf("bad = %+v", bad)
	}
	if len(recs) != 1 || recs[0].Password != "hunter2" {
		t.Fatalf("records = %+v", recs)
	}
}

// 选中的那几个账号：问的时候得把 ID 带过去。
func TestTheAccountsExportTakesTheWantedIDs(t *testing.T) {
	w, _ := newTestWebUI(t)
	var got []string
	w.Export = func(ctx context.Context, ids []string) ([]portability.Record, error) {
		got = ids
		return nil, nil
	}
	req := httptest.NewRequest(http.MethodGet, "/api/accounts/export?ids=acc_1,acc_2", nil)
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if len(got) != 2 || got[0] != "acc_1" || got[1] != "acc_2" {
		t.Fatalf("ids = %v", got)
	}
}

// 重登页上「能不能自己登回去」：有 cookie 也算数。
func TestTheReloginPageCountsTheAccountsWithACookie(t *testing.T) {
	w, s := newTestWebUI(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.CreateAccount(ctx, store.Account{
		ID: "acc_1", Name: "一号", Email: "one@example.com",
		Status: store.StatusSignedOut, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCookie(ctx, "acc_1", "cipher", now); err != nil {
		t.Fatal(err)
	}
	data, err := w.reloginData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if data["Can"] != 1 {
		t.Fatalf("can = %v", data["Can"])
	}
}

// 坏行里的秘密不进数据库的导入留痕。
func TestABadLineDoesNotLeakItsSecret(t *testing.T) {
	w, s := newTestWebUI(t)
	w.Import = func(ctx context.Context, recs []portability.Record) ([]provision.Result, error) {
		return []provision.Result{{Email: "one@example.com", OK: true}}, nil
	}
	list := "one@example.com|pw\n" + `{"email":"not-an-email","cookie":"_sid=secret"}` + "\n"
	body, err := json.Marshal(map[string]string{"list": list})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d, body = %s", rec.Code, rec.Body.String())
	}
	runs, err := s.ListImportRuns(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if strings.Contains(run.Results, "secret") {
			t.Fatalf("the run keeps the secret: %s", run.Results)
		}
	}
}
