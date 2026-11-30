package webser

import (
	"fmt"
	"log"
	"net/http"
	"os"
)

func upload(w http.ResponseWriter, r *http.Request) {
	handleUpload(w, r, uploadPage{clipDir: "./cut", filesDir: "./files", urlBase: ""})
}

func save(w http.ResponseWriter, r *http.Request) {
	writeClipboard(w, r, "./cut")
}

func remove(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	target, ok := fileUnder("./files", r.FormValue("name"))
	if !ok {
		fmt.Fprintf(w, "搞事\n")
		return
	}
	err := os.Remove(target)
	fmt.Fprintf(w, "ok, %v\n", err)
}

func Start() {
	// 创建一个自定义的处理器，用于添加返回头
	customHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 添加自定义的返回头
		w.Header().Set("Content-Disposition", "attachment")
		// 使用FileServer提供文件服务
		http.FileServer(http.Dir("./files")).ServeHTTP(w, r)
	})

	// 注册路由，将所有对"/files"路径的请求转发给文件服务器处理
	http.Handle("/files/", http.StripPrefix("/files", customHandler))

	http.HandleFunc("/upload", upload)
	http.HandleFunc("/save", save)
	http.HandleFunc("/remove", remove)

	// 网络剪切板（新增）：页面 + 按 key 存取文本，数据在 cut/board/ 下
	http.HandleFunc("/board", boardPage)
	http.HandleFunc("/board/", boardPage)
	http.HandleFunc("/api/save", apiBoardSave)
	http.HandleFunc("/api/get", apiBoardGet)
	http.HandleFunc("/api/delete", apiBoardDelete)

	// 私有页（新增）：和首页功能一样，但需要 NETCUT_PASSWORD 密码，数据独立在 cut/private、files/private
	http.HandleFunc("/private", privatePage)
	http.HandleFunc("/private/", privatePage)
	http.HandleFunc("/private/login", privateLogin)
	http.HandleFunc("/private/upload", privateOnly(privateUpload))
	http.HandleFunc("/private/save", privateOnly(privateSave))
	http.HandleFunc("/private/remove", privateOnly(privateRemove))
	http.Handle("/private/files/", privateFiles())

	http.HandleFunc("/", upload)
	err := http.ListenAndServe(":9600", nil)
	if err != nil {
		log.Fatal("ListenAndServe: ", err)
	}
}
