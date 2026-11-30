package webser

import (
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setPassword(t *testing.T, password string) {
	t.Helper()
	old, had := os.LookupEnv("NETCUT_PASSWORD")
	os.Setenv("NETCUT_PASSWORD", password)
	t.Cleanup(func() {
		if had {
			os.Setenv("NETCUT_PASSWORD", old)
		} else {
			os.Unsetenv("NETCUT_PASSWORD")
		}
	})
}

func TestPrivateCookieAuth(t *testing.T) {
	setPassword(t, "s3cret")

	if privateAuthorized(httptest.NewRequest("GET", "/private", nil)) {
		t.Fatal("request without cookie should be unauthorized")
	}

	req := httptest.NewRequest("GET", "/private", nil)
	req.AddCookie(&http.Cookie{Name: privateCookieName, Value: privateAuthToken()})
	if !privateAuthorized(req) {
		t.Fatal("cookie derived from password should be authorized")
	}

	forged := httptest.NewRequest("GET", "/private", nil)
	forged.AddCookie(&http.Cookie{Name: privateCookieName, Value: "forged"})
	if privateAuthorized(forged) {
		t.Fatal("forged cookie should be rejected")
	}

	if !privatePasswordOK("s3cret") {
		t.Fatal("correct password rejected")
	}
	if privatePasswordOK("wrong") || privatePasswordOK("") {
		t.Fatal("wrong or empty password accepted")
	}
}

func TestPrivateAuthTokenChangesWithPassword(t *testing.T) {
	setPassword(t, "one")
	first := privateAuthToken()
	setPassword(t, "two")
	second := privateAuthToken()
	if first == "" || second == "" || first == second {
		t.Fatalf("token should change with password: %q vs %q", first, second)
	}
}

func TestPrivateDisabledWithoutPassword(t *testing.T) {
	setPassword(t, "")
	if privateAuthToken() != "" {
		t.Fatal("token should be empty when password is not configured")
	}
	if privatePasswordOK("") {
		t.Fatal("empty password should never authenticate")
	}
	w := httptest.NewRecorder()
	privatePage(w, httptest.NewRequest("GET", "/private", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503 without password, got %d", w.Code)
	}
}

func TestPrivateLoginSetsCookie(t *testing.T) {
	setPassword(t, "s3cret")

	form := url.Values{"password": {"s3cret"}}
	req := httptest.NewRequest("POST", "/private/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	privateLogin(w, req)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("want redirect, got %d", w.Code)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("want 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != privateCookieName || c.Value != privateAuthToken() {
		t.Fatalf("unexpected cookie: %+v", c)
	}
	if !c.HttpOnly || c.MaxAge <= 0 || c.Path != "/private" {
		t.Fatalf("cookie should be long-lived, HttpOnly and scoped: %+v", c)
	}
}

func TestPrivateRemoveRejectsTraversal(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../content.txt", "a/b", `a\b`} {
		w := httptest.NewRecorder()
		privateRemove(w, httptest.NewRequest("POST", "/private/remove?name="+url.QueryEscape(name), nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("name %q: want 400, got %d", name, w.Code)
		}
	}
}

func TestListUploadsLinks(t *testing.T) {
	dir, err := ioutil.TempDir("", "netcut-list-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	if err := ioutil.WriteFile(filepath.Join(dir, "a b.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	privateList, err := listUploads(dir, "/private")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(privateList, "/private/files/a%20b.txt") {
		t.Fatalf("private link should be prefixed and escaped: %s", privateList)
	}

	homeList, err := listUploads(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(homeList, `data-name="`+filepath.Join(dir, "a b.txt")+`"`) {
		t.Fatalf("home list should keep the files/ path for delete: %s", homeList)
	}
	if !strings.Contains(homeList, `href="/files/a%20b.txt"`) {
		t.Fatalf("home download link should be escaped: %s", homeList)
	}
}

func TestFileUnder(t *testing.T) {
	for _, name := range []string{"files/a.txt", "./files/a.txt", "files/sub/a.txt"} {
		if _, ok := fileUnder("./files", name); !ok {
			t.Errorf("%q should be inside ./files", name)
		}
	}
	for _, name := range []string{"", "files", "files/..", "files/../x", "../x", "/etc/passwd", "other/x"} {
		if _, ok := fileUnder("./files", name); ok {
			t.Errorf("%q should be rejected", name)
		}
	}
}

func TestPrivateFilesOutsidePublic(t *testing.T) {
	pub, err := filepath.Abs("./files")
	if err != nil {
		t.Fatal(err)
	}
	priv, err := filepath.Abs(privateUploadPage.filesDir)
	if err != nil {
		t.Fatal(err)
	}
	if priv == pub || strings.HasPrefix(priv, pub+string(os.PathSeparator)) {
		t.Fatalf("private files dir %q must be outside public %q", priv, pub)
	}
}

func TestPreviewKind(t *testing.T) {
	cases := map[string]string{
		"notes.md":      "text",
		"a/b.txt":       "text",
		"Makefile":      "text",
		"Dockerfile":    "text",
		"README":        "text",
		"photo.PNG":     "image",
		"icon.svg":      "image",
		"report.pdf":    "",
		"archive.zip":   "",
		"data.bin":      "",
		"no-extension":  "",
		"image.unknown": "",
	}
	for name, want := range cases {
		if got := previewKind(name); got != want {
			t.Errorf("previewKind(%q) = %q, want %q", name, got, want)
		}
	}
}
