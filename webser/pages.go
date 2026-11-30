package webser

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/ioutil"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// uploadPage 描述一套「文件上传 + 剪贴板」页面使用的目录和 URL 前缀。
// 首页和 /private 共用同一套模板与处理逻辑，只是数据目录、链接前缀不同。
type uploadPage struct {
	clipDir  string // content.txt 所在目录
	filesDir string // 上传文件目录
	urlBase  string // 链接前缀，首页为 ""，私有页为 "/private"
}

func newUploadToken() string {
	h := md5.New()
	h.Write([]byte(strconv.FormatInt(time.Now().Unix(), 10)))
	return hex.EncodeToString(h.Sum(nil))
}

func renderUpload(w http.ResponseWriter, p uploadPage) {
	content, _ := ioutil.ReadFile(filepath.Join(p.clipDir, "content.txt"))
	list, err := listUploads(p.filesDir, p.urlBase)
	if err != nil {
		log.Println("list uploads: ", err)
	}
	data := map[string]interface{}{
		"token": template.HTML(newUploadToken()),
		"list":  template.HTML(list),
		// 交给模板转义，避免内容里的 </textarea> 之类破坏页面。
		"content": string(content),
		"base":    p.urlBase,
	}
	t, err := template.ParseFiles("./view/upload.ctpl")
	if err != nil {
		log.Println("parse upload template: ", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	if err := t.Execute(w, data); err != nil {
		log.Println("execute upload template: ", err)
	}
}

const fileIcon = `<svg class="file-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/></svg>`

var previewTextExt = map[string]bool{
	".txt": true, ".text": true, ".md": true, ".markdown": true, ".mdx": true,
	".log": true, ".json": true, ".xml": true, ".csv": true, ".tsv": true,
	".yaml": true, ".yml": true, ".ini": true, ".conf": true, ".cfg": true,
	".toml": true, ".env": true, ".properties": true,
	".go": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true,
	".jsx": true, ".css": true, ".scss": true, ".less": true, ".html": true, ".htm": true,
	".py": true, ".rb": true, ".php": true, ".java": true, ".kt": true, ".c": true,
	".h": true, ".cpp": true, ".hpp": true, ".cs": true, ".rs": true, ".swift": true,
	".sh": true, ".bash": true, ".zsh": true, ".bat": true, ".ps1": true, ".sql": true,
	".vue": true, ".svelte": true, ".mod": true, ".sum": true,
	".gitignore": true, ".gitattributes": true, ".editorconfig": true,
}

var previewImageExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".bmp": true, ".avif": true, ".ico": true, ".svg": true,
}

var previewTextNames = map[string]bool{
	"makefile": true, "dockerfile": true, "readme": true, "license": true,
}

// previewKind 返回文件能否在页面里直接查看："text"、"image"，否则空串。
func previewKind(name string) string {
	base := path.Base(name)
	ext := strings.ToLower(path.Ext(base))
	switch {
	case previewImageExt[ext]:
		return "image"
	case previewTextExt[ext]:
		return "text"
	case ext == "" && previewTextNames[strings.ToLower(base)]:
		return "text"
	}
	return ""
}

func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n >= div*unit && exp < 3 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTP"[exp])
}

type uploadEntry struct {
	rel  string
	size int64
	mod  time.Time
}

func listUploads(filesDir, urlBase string) (string, error) {
	var entries []uploadEntry
	err := filepath.Walk(filesDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == filesDir || info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(filepath.Clean(filesDir), path)
		if err != nil {
			return err
		}
		entries = append(entries, uploadEntry{
			rel:  filepath.ToSlash(rel),
			size: info.Size(),
			mod:  info.ModTime(),
		})
		return nil
	})
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	// 新上传的排在前面，文件多了也不用往下翻。
	sort.Slice(entries, func(i, j int) bool { return entries[i].mod.After(entries[j].mod) })

	var list string
	for _, e := range entries {
		href := urlBase + "/files/" + url.PathEscape(e.rel)
		// 首页的删除接口按 "files/xxx" 取路径，私有页只传文件名。
		delName := e.rel
		if urlBase == "" {
			delName = filepath.ToSlash(filepath.Join(filesDir, e.rel))
		}
		view := ""
		if kind := previewKind(e.rel); kind != "" {
			view = fmt.Sprintf(`<a href="%s" class="view" data-kind="%s">查看</a>`,
				html.EscapeString(href), kind)
		}

		list += fmt.Sprintf(`<li class="file-row" data-name="%s" data-size="%d">%s<div class="file-meta"><span class="file-name" title="%s">%s</span><span class="file-size">%s · %s</span></div><div class="file-ops">%s<a href="%s" download>下载</a><a href="#" class="danger" onclick="deleteFile(this.closest('.file-row').dataset.name);return false;">删除</a></div></li>`,
			html.EscapeString(delName), e.size, fileIcon,
			html.EscapeString(e.rel), html.EscapeString(e.rel),
			formatSize(e.size), formatModTime(e.mod),
			view, html.EscapeString(href))
	}
	return list, nil
}

func formatModTime(t time.Time) string {
	if t.Year() == time.Now().Year() {
		return t.Format("01-02 15:04")
	}
	return t.Format("2006-01-02")
}

// 单文件上传上限。注意 multipart 解析的 32 MB 只是内存缓冲阈值，超过会落临时文件，
// 真正的上限靠 MaxBytesReader 和 FileHeader.Size 来卡。
const maxUploadSize = 200 << 20 // 200 MiB

func handleUpload(w http.ResponseWriter, r *http.Request, p uploadPage) {
	r.ParseForm()
	if r.Method == "GET" {
		renderUpload(w, p)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+(1<<20)) // 多留 1 MB 给 multipart 头
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		fmt.Println("parse multipart err: ", err)
		http.Error(w, "文件过大或格式错误（单个文件最大 200 MB）", http.StatusRequestEntityTooLarge)
		return
	}
	fmt.Println("Form:               ", r.Form)
	fmt.Println("PostForm:           ", r.PostForm)
	token := r.FormValue("token")
	if token != "" {
		//验证token的合法性
		fmt.Println("token: ", token)
	} else {
		//不存在token报错
		fmt.Println("token is nil or empty")
	}

	file, handler, err := r.FormFile("uploadfile")
	if err != nil {
		fmt.Println("form file err: ", err)
		http.Error(w, "upload failed", http.StatusBadRequest)
		return
	}
	defer file.Close()

	if handler.Size > maxUploadSize {
		http.Error(w, "文件超过 200 MB", http.StatusRequestEntityTooLarge)
		return
	}

	if err := os.MkdirAll(p.filesDir, 0755); err != nil {
		fmt.Println("mkdir err: ", err)
		http.Error(w, "upload failed", http.StatusInternalServerError)
		return
	}
	f, err := os.OpenFile(filepath.Join(p.filesDir, filepath.Base(handler.Filename)),
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		fmt.Println("open file err: ", err)
		http.Error(w, "upload failed", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	fmt.Fprintf(w, "%v", handler.Header)
	io.Copy(f, file)
}

func writeClipboard(w http.ResponseWriter, r *http.Request, dir string) {
	r.ParseMultipartForm(32 << 20)
	content := r.FormValue("content")
	if err := os.MkdirAll(dir, 0755); err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	if err := ioutil.WriteFile(filepath.Join(dir, "content.txt"), []byte(content), 0666); err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	fmt.Fprintf(w, "ok\n")
}

// fileUnder 返回 dir 内的绝对路径；name 越出 dir 时返回 false。
func fileUnder(dir, name string) (string, bool) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	target, err := filepath.Abs(name)
	if err != nil {
		return "", false
	}
	if target == root || !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return "", false
	}
	return target, true
}
