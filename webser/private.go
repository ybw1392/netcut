package webser

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	privateCookieName = "netcut_private"
	privateCookieAge  = 10 * 365 * 24 * 60 * 60 // 约 10 年，够用了
)

// 私有页使用独立的数据目录，和首页互不影响。
var privateUploadPage = uploadPage{
	clipDir: "./cut/private",
	// 放在公开的 ./files 之外，避免私有文件出现在首页列表或 /files/ 下载里。
	filesDir: "./private/files",
	urlBase:  "/private",
}

// 密码通过 NETCUT_PASSWORD 环境变量配置，未配置时私有页不可用。
func privatePassword() string {
	return os.Getenv("NETCUT_PASSWORD")
}

// cookie 里放的是由密码派生的 token，重启后仍然有效，密码一换旧 cookie 就失效。
func privateAuthToken() string {
	password := privatePassword()
	if password == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write([]byte("netcut-private-auth"))
	return hex.EncodeToString(mac.Sum(nil))
}

func privateAuthorized(r *http.Request) bool {
	want := privateAuthToken()
	if want == "" {
		return false
	}
	c, err := r.Cookie(privateCookieName)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(want)) == 1
}

func privatePasswordOK(input string) bool {
	want := privatePassword()
	if want == "" || input == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(input), []byte(want)) == 1
}

func privateOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !privateAuthorized(r) {
			http.Error(w, "unauthorized: 请先访问 /private 登录", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func setPrivateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     privateCookieName,
		Value:    privateAuthToken(),
		Path:     "/private",
		MaxAge:   privateCookieAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func privatePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/private/" {
		http.Redirect(w, r, "/private", http.StatusMovedPermanently)
		return
	}
	if privatePassword() == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="UTF-8"><title>私有页未启用</title></head>
<body style="font-family:sans-serif;max-width:520px;margin:80px auto;line-height:1.7">
<h2>私有页未启用</h2>
<p>请设置 <code>NETCUT_PASSWORD</code> 环境变量后重启服务，例如：</p>
<pre>NETCUT_PASSWORD='你的密码' go run .</pre>
</body></html>`)
		return
	}
	if !privateAuthorized(r) {
		renderPrivateLogin(w, "")
		return
	}
	renderUpload(w, privateUploadPage)
}

func renderPrivateLogin(w http.ResponseWriter, msg string) {
	t, err := template.ParseFiles("./view/private_login.html")
	if err != nil {
		log.Println("parse private login template: ", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	if err := t.Execute(w, map[string]string{"error": msg}); err != nil {
		log.Println("execute private login template: ", err)
	}
}

func privateLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Redirect(w, r, "/private", http.StatusSeeOther)
		return
	}
	if privatePassword() == "" {
		http.Error(w, "私有页未启用，请设置 NETCUT_PASSWORD", http.StatusServiceUnavailable)
		return
	}
	r.ParseForm()
	if !privatePasswordOK(r.FormValue("password")) {
		renderPrivateLogin(w, "密码不正确")
		return
	}
	setPrivateCookie(w)
	http.Redirect(w, r, "/private", http.StatusSeeOther)
}

func privateUpload(w http.ResponseWriter, r *http.Request) {
	handleUpload(w, r, privateUploadPage)
}

func privateSave(w http.ResponseWriter, r *http.Request) {
	writeClipboard(w, r, privateUploadPage.clipDir)
}

func privateRemove(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	name := r.FormValue("name")
	// 私有页只接受纯文件名，杜绝 ../ 这类路径穿越。
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		http.Error(w, "bad file name", http.StatusBadRequest)
		return
	}
	err := os.Remove(filepath.Join(privateUploadPage.filesDir, name))
	fmt.Fprintf(w, "ok, %v\n", err)
}

func privateFiles() http.Handler {
	fs := http.StripPrefix("/private/files", http.FileServer(http.Dir(privateUploadPage.filesDir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !privateAuthorized(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Disposition", "attachment")
		fs.ServeHTTP(w, r)
	})
}
