# netcut

局域网里用的网络剪切板：在浏览器中传文本、传文件，手机和电脑之间复制粘贴不用再发消息给自己。

## 功能

- `/` 公开页：共享文本 + 文件上传/下载
- `/board` 内容剪贴板：按 key 存取文本，多个 key 互不影响
- `/private` 私有页：同样的功能，需要密码，数据独立存放

## 运行

```sh
go run .
```

默认监听 `:9600`。私有页需要先设置密码：

```sh
NETCUT_PASSWORD='你的密码' go run .
```

不设置 `NETCUT_PASSWORD` 时，`/private` 会提示未启用。

## 数据目录

| 路径 | 内容 |
| --- | --- |
| `cut/content.txt` | 公开页的文本 |
| `cut/board/<key>.txt` | 内容剪贴板，每个 key 一个文件 |
| `files/` | 公开页上传的文件 |
| `cut/private/content.txt` | 私有页的文本 |
| `private/files/` | 私有页上传的文件 |

`files/`、`private/files/` 和上传的数据不会提交到 Git。公开页没有鉴权，只适合在可信的局域网内使用。

## 测试

```sh
go test ./...
```
