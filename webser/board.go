package webser

import (
	"encoding/json"
	"errors"
	"io/ioutil"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// 网络剪切板的数据目录，每个 key 对应一个文本文件。
var boardDir = "./cut/board"

// key 会直接拼进文件名，因此只允许字母、数字、- 和 _，并限制长度。
var boardKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const maxBoardValue = 1 << 20 // 单条内容上限 1 MiB

var errInvalidKey = errors.New("invalid key")

type boardResp struct {
	Status int    `json:"status"`
	Msg    string `json:"msg,omitempty"`
	Value  string `json:"value"`
}

func writeBoardJSON(w http.ResponseWriter, v boardResp) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func boardFilePath(key string) (string, error) {
	if !boardKeyRe.MatchString(key) {
		return "", errInvalidKey
	}
	return filepath.Join(boardDir, key+".txt"), nil
}

func readBoard(key string) (string, error) {
	path, err := boardFilePath(key)
	if err != nil {
		return "", err
	}
	b, err := ioutil.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func writeBoard(key, value string) error {
	path, err := boardFilePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(boardDir, 0755); err != nil {
		return err
	}
	// 先写临时文件再重命名，避免读取方看到写了一半的内容。
	f, err := ioutil.TempFile(boardDir, ".tmp-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.WriteString(value); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func deleteBoard(key string) error {
	path, err := boardFilePath(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func boardPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	http.ServeFile(w, r, "./view/board.html")
}

func apiBoardSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBoardValue+4096)
	if err := r.ParseForm(); err != nil {
		writeBoardJSON(w, boardResp{Msg: "内容过大或格式错误"})
		return
	}
	key := r.FormValue("key")
	if err := writeBoard(key, r.FormValue("value")); err != nil {
		if errors.Is(err, errInvalidKey) {
			writeBoardJSON(w, boardResp{Msg: "key 不合法：只能包含字母、数字、- 和 _，最长 64 位"})
			return
		}
		writeBoardJSON(w, boardResp{Msg: "保存失败"})
		return
	}
	writeBoardJSON(w, boardResp{Status: 1})
}

func apiBoardGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	value, err := readBoard(r.URL.Query().Get("key"))
	if err != nil {
		switch {
		case errors.Is(err, errInvalidKey):
			writeBoardJSON(w, boardResp{Msg: "key 不合法：只能包含字母、数字、- 和 _，最长 64 位"})
		case os.IsNotExist(err):
			writeBoardJSON(w, boardResp{Msg: "内容不存在"})
		default:
			writeBoardJSON(w, boardResp{Msg: "读取失败"})
		}
		return
	}
	writeBoardJSON(w, boardResp{Status: 1, Value: value})
}

func apiBoardDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := deleteBoard(r.FormValue("key")); err != nil {
		if errors.Is(err, errInvalidKey) {
			writeBoardJSON(w, boardResp{Msg: "key 不合法：只能包含字母、数字、- 和 _，最长 64 位"})
			return
		}
		writeBoardJSON(w, boardResp{Msg: "删除失败"})
		return
	}
	writeBoardJSON(w, boardResp{Status: 1})
}
