package webser

import (
	"io/ioutil"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func withTempBoardDir(t *testing.T) {
	t.Helper()
	dir, err := ioutil.TempDir("", "netcut-board-")
	if err != nil {
		t.Fatal(err)
	}
	old := boardDir
	boardDir = dir
	t.Cleanup(func() {
		boardDir = old
		os.RemoveAll(dir)
	})
}

func TestBoardKeyValidation(t *testing.T) {
	valid := []string{"a", "abc123", "A1_-", strings.Repeat("x", 64)}
	for _, key := range valid {
		if _, err := boardFilePath(key); err != nil {
			t.Errorf("key %q should be valid, got %v", key, err)
		}
	}

	invalid := []string{
		"", " ", "..", "../x", "a/b", `a\b`, ".hidden", "a.txt",
		"中文", "a b", strings.Repeat("x", 65),
	}
	for _, key := range invalid {
		if _, err := boardFilePath(key); err == nil {
			t.Errorf("key %q should be rejected", key)
		}
	}
}

func TestBoardRoundTrip(t *testing.T) {
	withTempBoardDir(t)

	value := "第一行\n第二行 <tag> & \"quote\""
	if err := writeBoard("demo", value); err != nil {
		t.Fatal(err)
	}
	got, err := readBoard("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got != value {
		t.Fatalf("got %q, want %q", got, value)
	}

	if err := deleteBoard("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := readBoard("demo"); !os.IsNotExist(err) {
		t.Fatalf("want not exist after delete, got %v", err)
	}
	// 删除不存在的 key 视为成功。
	if err := deleteBoard("demo"); err != nil {
		t.Fatalf("delete missing key: %v", err)
	}
}

func TestBoardHandlers(t *testing.T) {
	withTempBoardDir(t)

	save := httptest.NewRequest("POST", "/api/save",
		strings.NewReader(url.Values{"key": {"k1"}, "value": {"你好"}}.Encode()))
	save.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	apiBoardSave(w, save)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":1`) {
		t.Fatalf("save: code=%d body=%s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	apiBoardGet(w, httptest.NewRequest("GET", "/api/get?key=k1", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"value":"你好"`) {
		t.Fatalf("get: code=%d body=%s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	del := httptest.NewRequest("POST", "/api/delete", strings.NewReader("key=k1"))
	del.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	apiBoardDelete(w, del)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":1`) {
		t.Fatalf("delete: code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestBoardHandlersRejectBadInput(t *testing.T) {
	withTempBoardDir(t)

	save := httptest.NewRequest("POST", "/api/save",
		strings.NewReader(url.Values{"key": {"../x"}, "value": {"x"}}.Encode()))
	save.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	apiBoardSave(w, save)
	if !strings.Contains(w.Body.String(), `"status":0`) {
		t.Fatalf("traversal key should be rejected, body=%s", w.Body.String())
	}

	w = httptest.NewRecorder()
	apiBoardSave(w, httptest.NewRequest("GET", "/api/save", nil))
	if w.Code != 405 {
		t.Fatalf("GET /api/save: want 405, got %d", w.Code)
	}
}
