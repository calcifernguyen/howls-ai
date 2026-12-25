package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// tokenServer: giả token endpoint, đếm số lần gọi, trả token mới.
func tokenServer(t *testing.T, target *string, resp map[string]any) *int {
	n := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*n++
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["grant_type"] != "refresh_token" || body["refresh_token"] != "old-rt" || body["client_id"] == "" {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	old := *target
	*target = srv.URL
	t.Cleanup(func() { *target = old })
	return n
}

func TestClaudeTokenRefreshesAndWritesKeychain(t *testing.T) {
	tempHome(t)
	calls := tokenServer(t, &claudeTokenURL, map[string]any{"access_token": "new-at", "refresh_token": "new-rt", "expires_in": 3600})
	store := map[string][]byte{}
	oldGet, oldSet := keychain, keychainSet
	t.Cleanup(func() { keychain, keychainSet = oldGet, oldSet })
	keychain = func(s, a string) ([]byte, error) {
		if b, ok := store[s]; ok {
			return b, nil
		}
		return nil, os.ErrNotExist
	}
	keychainSet = func(s, a string, v []byte) error { store[s] = v; return nil }
	svc := keychainService("", false)
	store[svc] = []byte(`{"claudeAiOauth":{"accessToken":"old-at","refreshToken":"old-rt","expiresAt":1,"subscriptionType":"max"},"other":1}`)

	tok, err := (claude{}).token("main")
	if err != nil || tok != "new-at" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	s := string(store[svc])
	if !strings.Contains(s, `"refreshToken":"new-rt"`) || !strings.Contains(s, `"subscriptionType":"max"`) || !strings.Contains(s, `"other":1`) {
		t.Errorf("keychain = %s", s)
	}
	if tok, _ := (claude{}).token("main"); tok != "new-at" || *calls != 1 {
		t.Errorf("còn hạn thì không refresh lại: calls = %d", *calls)
	}
}

func TestGptTokenRefreshesAndWritesAuthJSON(t *testing.T) {
	h := tempHome(t)
	jwt := func(exp time.Time) string {
		p, _ := json.Marshal(map[string]any{"exp": exp.Unix()})
		return "x." + base64.RawURLEncoding.EncodeToString(p) + ".y"
	}
	fresh := jwt(time.Now().Add(time.Hour))
	calls := tokenServer(t, &codexTokenURL, map[string]any{"access_token": fresh, "refresh_token": "new-rt", "id_token": "new-id"})
	f := filepath.Join(h, ".codex", "auth.json")
	os.MkdirAll(filepath.Dir(f), 0o700)
	auth, _ := json.Marshal(map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{"access_token": jwt(time.Now().Add(-time.Hour)), "refresh_token": "old-rt", "account_id": "acc"}})
	os.WriteFile(f, auth, 0o600)

	tk, err := (gpt{}).token("main")
	if err != nil || tk.AccessToken != fresh || tk.AccountID != "acc" {
		t.Fatalf("token = %+v, %v", tk, err)
	}
	b, _ := os.ReadFile(f)
	if s := string(b); !strings.Contains(s, `"refresh_token": "new-rt"`) || !strings.Contains(s, `"auth_mode": "chatgpt"`) || !strings.Contains(s, "last_refresh") {
		t.Errorf("auth.json = %s", s)
	}
	if fi, _ := os.Stat(f); !modeOK(fi, 0o600) {
		t.Errorf("mode = %v", fi.Mode())
	}
	(gpt{}).token("main")
	if *calls != 1 {
		t.Errorf("calls = %d", *calls)
	}
}

func TestRefreshFailureKeepsCredential(t *testing.T) {
	h := tempHome(t)
	tokenServer(t, &codexTokenURL, nil) // refresh_token khác old-rt => 400
	f := filepath.Join(h, ".codex", "auth.json")
	os.MkdirAll(filepath.Dir(f), 0o700)
	orig := `{"tokens":{"access_token":"x.eyJleHAiOjF9.y","refresh_token":"dead"}}`
	os.WriteFile(f, []byte(orig), 0o600)
	if _, err := (gpt{}).token("main"); err == nil || !strings.Contains(err.Error(), "refresh lỗi") {
		t.Errorf("err = %v", err)
	}
	if b, _ := os.ReadFile(f); string(b) != orig {
		t.Errorf("refresh lỗi không được sửa auth.json: %s", b)
	}
}

func TestAgyRefreshTriesClientPairsAndSavesWorkingOne(t *testing.T) {
	skipWindows(t)
	tempHome(t)
	t.Setenv("HOWL_AGY_OAUTH_CLIENT_ID", "")
	t.Setenv("HOWL_AGY_OAUTH_CLIENT_SECRET", "")
	id1, id2 := "111-"+strings.Repeat("a", 32)+".apps.googleusercontent.com", "222-"+strings.Repeat("b", 32)+".apps.googleusercontent.com"
	s1, s2 := "GOCSPX-"+strings.Repeat("A", 28), "GOCSPX-"+strings.Repeat("B", 28)
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "agy"), []byte("x"+id1+"\x00"+s1+"\x00"+id2+"\x00"+s2), 0o755)
	t.Setenv("PATH", bin)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		r.ParseForm()
		if r.Form.Get("client_id") != id2 || r.Form.Get("client_secret") != s2 {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"unauthorized_client"}`))
			return
		}
		w.Write([]byte(`{"access_token":"ok"}`))
	}))
	defer srv.Close()
	old := agyTokenURL
	agyTokenURL = srv.URL
	defer func() { agyTokenURL = old }()

	tok, err := (agy{}).accessToken(agyToken{RefreshToken: "r", Expiry: time.Now().Add(-time.Hour)})
	if err != nil || tok != "ok" {
		t.Fatalf("tok = %q, %v", tok, err)
	}
	if c, _ := loadConfig(); c.AgyOAuth.ClientID != id2 || c.AgyOAuth.ClientSecret != s2 {
		t.Errorf("config = %+v", c.AgyOAuth)
	}
	calls = 0
	(agy{}).accessToken(agyToken{RefreshToken: "r", Expiry: time.Now().Add(-time.Hour)})
	if calls != 1 {
		t.Errorf("lần sau phải dùng cặp đã lưu: calls = %d", calls)
	}
}

// Credential > 2KB từng bị `security -i` cắt cụt: ghi keychain thật rồi đọc lại đủ byte.
func TestKeychainSetKeepsLargeValue(t *testing.T) {
	if _, err := exec.LookPath("security"); err != nil {
		t.Skip("không có security (không phải macOS)")
	}
	const svc, acct = "howl-test-large", "howl-test"
	t.Cleanup(func() { exec.Command("security", "delete-generic-password", "-s", svc, "-a", acct).Run() })
	v := []byte(`{"claudeAiOauth":{"accessToken":"` + strings.Repeat("x", 4300) + `"}}`)
	if err := keychainSet(svc, acct, v); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateConfigKeepsConcurrentWrites(t *testing.T) {
	tempHome(t)
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			if err := updateConfig(func(c *config) {
				if c.Default == nil {
					c.Default = map[string]string{}
				}
				c.Default[fmt.Sprint("k", i)] = "v"
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if c, err := loadConfig(); err != nil || len(c.Default) != 40 {
		t.Errorf("còn %d/40 lần ghi, err %v", len(c.Default), err)
	}
}
