package webser

import (
	"encoding/hex"
	"os"

	//"io"
	"crypto/md5"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"html/template"
	"net/http"
	"reflect"
)

type MyMux struct {
}

func (p *MyMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		sayHelloName(w, r)
		return
	}
	if r.URL.Path == "/about" {
		about(w, r)
		return
	}
	if r.URL.Path == "/login" {
		login(w, r)
		return
	}
	if r.URL.Path == "/upload" {
		upload(w, r)
		return
	}

	if r.URL.Path == "/save" {
		save(w, r)
		return
	}
	http.NotFound(w, r)
	return
}

func sayHelloName(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	fmt.Println(r.Form)
	fmt.Println("path: ", r.URL.Path)
	fmt.Println("scheme: ", r.URL.Scheme)
	fmt.Println(r.Form["url_long"])
	for k, v := range r.Form {
		fmt.Println("key: ", k)
		fmt.Println("val: ", strings.Join(v, " "))
	}
	fmt.Fprintf(w, "hello chain!")
	fmt.Println(string(reflect.ValueOf(w).Elem().FieldByName("w").Elem().FieldByName("buf").Bytes()))
	time.Sleep(5 * time.Second)
}

func about(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(32 << 20)
	fmt.Fprintf(os.Stdout, "1111111%+v", r.Form)
	for k := range r.Form {
		fmt.Println(k)
	}

	fmt.Fprintf(w, "i am chain, from shanghai")
}

func login(w http.ResponseWriter, r *http.Request) {
	r.ParseForm() //解析form
	fmt.Println("method: ", r.Method)
	if r.Method == "GET" {
		time := time.Now().Unix()
		h := md5.New()
		h.Write([]byte(strconv.FormatInt(time, 10)))
		token := hex.EncodeToString(h.Sum(nil))
		t, _ := template.ParseFiles("./view/login.ctpl")
		t.Execute(w, token)
	} else if r.Method == "POST" {
		token := r.Form.Get("token")
		if token != "" {
			//验证token的合法性
		} else {
			//不存在token报错
		}
		if len(r.Form["username"][0]) == 0 {
			fmt.Fprintf(w, "username: null or empty \n")
		}
		age, err := strconv.Atoi(r.Form.Get("age"))
		if err != nil {
			fmt.Fprintf(w, "age: The format of the input is not correct \n")
		}
		if age < 18 {
			fmt.Fprintf(w, "age: Minors are not registered \n")
		}

		if m, _ := regexp.MatchString(`^([\w\.\_]{2,10})@(\w{1,}).([a-z]{2,4})$`,
			r.Form.Get("email")); !m {
			fmt.Fprintf(w, "email: The format of the input is not correct \n")
		}
	}
}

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
	//http.HandleFunc("/hello", nil)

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
	//mux := &MyMux{}
	//err := http.ListenAndServe(":9098", mux)
	//if err != nil {
	//	log.Fatal("ListenAndServe: ", err)
	//}
}
