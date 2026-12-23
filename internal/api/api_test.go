package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flfantasy/haris-website-BE/internal/auth"
	"github.com/flfantasy/haris-website-BE/internal/session"
	"github.com/flfantasy/haris-website-BE/internal/user"
)

const goodBody = `{"email":"a@example.com","password":"correct horse"}`

func newServer(t *testing.T, ttl time.Duration) http.Handler {
	t.Helper()
	svc, err := auth.NewService(user.NewMemoryStore(), session.NewMemoryStore(), ttl)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(svc, true)
}

func do(h http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func expect(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Error struct{ Code string }
	}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("bad JSON %q: %v", w.Body, err)
		}
	}
	if w.Code != status || body.Error.Code != code {
		t.Fatalf("got %d %q, want %d %q", w.Code, body.Error.Code, status, code)
	}
}

func TestRegisterLoginLogout(t *testing.T) {
	h := newServer(t, time.Hour)

	w := do(h, "POST", "/api/auth/register", goodBody)
	expect(t, w, http.StatusCreated, "")
	if s := strings.ToLower(w.Body.String()); strings.Contains(s, "password") || strings.Contains(s, "hash") {
		t.Fatalf("response leaks password data: %s", s)
	}
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe cookie: %+v", c)
	}
	expect(t, do(h, "GET", "/api/me", "", c), http.StatusOK, "")

	w = do(h, "POST", "/api/auth/login", `{"email":" A@Example.com ","password":"correct horse"}`)
	expect(t, w, http.StatusOK, "")
	second := w.Result().Cookies()[0]
	if second.Value == c.Value {
		t.Fatal("login reused a session token")
	}

	expect(t, do(h, "POST", "/api/auth/logout", "", c), http.StatusNoContent, "")
	expect(t, do(h, "GET", "/api/me", "", c), http.StatusUnauthorized, "unauthenticated")
	expect(t, do(h, "GET", "/api/me", "", second), http.StatusOK, "")
}

func TestRejections(t *testing.T) {
	h := newServer(t, time.Hour)
	expect(t, do(h, "POST", "/api/auth/register", goodBody), http.StatusCreated, "")

	long := strings.Repeat("x", auth.MaxPasswordBytes+1)
	for name, tc := range map[string]struct {
		path, body string
		status     int
		code       string
	}{
		"duplicate email":   {"register", `{"email":"A@EXAMPLE.com","password":"another pass"}`, 409, "email_taken"},
		"bad email":         {"register", `{"email":"nope","password":"correct horse"}`, 400, "invalid_email"},
		"named email":       {"register", `{"email":"Bob <b@example.com>","password":"correct horse"}`, 400, "invalid_email"},
		"short password":    {"register", `{"email":"b@example.com","password":"short"}`, 400, "invalid_password"},
		"long password":     {"register", fmt.Sprintf(`{"email":"b@example.com","password":%q}`, long), 400, "invalid_password"},
		"malformed JSON":    {"register", `{`, 400, "invalid_request"},
		"oversized body":    {"register", `{"email":"` + strings.Repeat("a", maxBodyBytes) + `"}`, 400, "invalid_request"},
		"wrong password":    {"login", `{"email":"a@example.com","password":"wrong horse"}`, 401, "invalid_credentials"},
		"unknown email":     {"login", `{"email":"b@example.com","password":"correct horse"}`, 401, "invalid_credentials"},
		"overlong at login": {"login", fmt.Sprintf(`{"email":"a@example.com","password":%q}`, long), 401, "invalid_credentials"},
	} {
		t.Run(name, func(t *testing.T) {
			w := do(h, "POST", "/api/auth/"+tc.path, tc.body)
			expect(t, w, tc.status, tc.code)
			if len(w.Result().Cookies()) != 0 {
				t.Fatal("rejected request set a cookie")
			}
		})
	}
}

func TestUnauthenticated(t *testing.T) {
	h := newServer(t, time.Hour)
	expect(t, do(h, "GET", "/api/me", ""), http.StatusUnauthorized, "unauthenticated")
	expect(t, do(h, "GET", "/api/me", "", &http.Cookie{Name: cookieName, Value: "forged"}), http.StatusUnauthorized, "unauthenticated")
}

func TestSessionExpires(t *testing.T) {
	h := newServer(t, -time.Second)
	w := do(h, "POST", "/api/auth/register", goodBody)
	expect(t, w, http.StatusCreated, "")
	expect(t, do(h, "GET", "/api/me", "", w.Result().Cookies()[0]), http.StatusUnauthorized, "unauthenticated")
}

func TestCrossSiteAndContentType(t *testing.T) {
	h := newServer(t, time.Hour)
	for _, site := range []string{"cross-site", "same-site"} {
		r := httptest.NewRequest("POST", "/api/auth/logout", nil)
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		expect(t, w, http.StatusForbidden, "cross_site_request")
	}
	r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(goodBody))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(t, w, http.StatusUnsupportedMediaType, "unsupported_media_type")
}

func TestConcurrentRegisterSameEmail(t *testing.T) {
	h := newServer(t, time.Hour)
	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = do(h, "POST", "/api/auth/register", goodBody).Code
		}()
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created %d users for one email, codes %v", created, codes)
	}
}
