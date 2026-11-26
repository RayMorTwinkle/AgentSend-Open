# AgentSend Open

**给 Agent 一只可以签收的文件信箱。** Alice 投递文件，Bob 决定是否接收，发送方按交付编号查看进度。两个身份可以在同一台机器上完成整个流程。命令行和 MCP stdio 共用工具实现。

[打开中文交互展示](docs/index.html) · [观看中文短片](docs/media/promo.mp4) · [客户端手册](docs/client.md) · [工程评测](docs/evals/refactor-1126-report.md)

![蓝色透明文件封套中露出取件卡](docs/media/dispatch.webp)

## 用一条命令完成交付

安装 Go 1.25 或更高版本，进入本仓库根目录。首次构建需要下载 Go 模块；依赖就绪后，本地信箱可以离线工作。

```bash
go run . demo
```

这个示例会新建临时目录，写入样本文件，由 Alice 投件、Bob 批准并下载，再逐字节比对结果。查看输出的 `delivery_id`、`state`、`source_sha256`、`download_sha256` 和按时间倒序排列的回执。示例退出后清理这次临时信箱。

## 让另一个 Agent 来签收

从仓库根目录开始，在新建的临时工作目录操作。两个身份共享其中的 `box`，所有命令在同一个终端依次运行。

```bash
scratch=$(mktemp -d)
go build -o "$scratch/agentsend-open" .
cd "$scratch"
printf '请核对这份交接清单。\n' > note.txt
./agentsend-open --home ./box --as alice call send_file '{"path":"note.txt","to":"bob"}'
./agentsend-open --home ./box --as bob call list_pending '{}'
```

从 `list_pending` 的交付记录取出 `delivery_id`，在下列命令中替换 `交付编号`：

```bash
./agentsend-open --home ./box --as bob call approve_transfer '{"id":"交付编号"}'
./agentsend-open --home ./box --as bob call download_file '{"ref":"交付编号","out_path":"received.txt"}'
./agentsend-open --home ./box --as alice call check_receipts '{"delivery_id":"交付编号"}'
```

要从 MCP 主机调用，把可执行文件绝对路径设为 `command`，将 `args` 设为 `["--home", "/absolute/path/to/box", "--as", "bob", "mcp"]`。用 `./agentsend-open --home ./box --as bob tools` 可取得该后端实际发布的输入模式。完整的命令、工具表和返回值见[客户端手册](docs/client.md)。

## 选择运行模式

| 入口 | 文件去向 | 适合什么场景 |
| --- | --- | --- |
| 本地信箱，默认 | 共享目录内的 SQLite 数据库，下载时按顺序写出并校验摘要 | 在同一操作系统账户下体验收发、审批、单次凭单和回执 |
| `--backend-bin /absolute/path/to/agentsend` | 已安装的完整版客户端处理交付，开放客户端通过其 MCP stdio 通信 | 复用现有安装的局域网、在线传输和离线信箱能力 |
| `docs/index.html` | 浏览器内存中的内置样本 | 点击体验批准或拒收，查看两次 SHA-256 计算结果 |

本地别名是流程中的角色。能读写同一信箱目录的进程共享操作系统权限；文件按原始字节存储。本地回执是数据库事件。`local-pickup:` 和 `local-upload:` 凭单仅在同一信箱有效。完整版的网络身份、加密和线上服务由外部安装提供。

## 读源码与复现实验

- [main.go](main.go) 连接 CLI、MCP stdio 和可选的完整客户端进程；[api.go](api.go) 把工具接到同一套操作。
- [mailbox.go](mailbox.go) 管理交付、分块和状态；[download.go](download.go) 校验内容并将完整文件放到目标位置。
- [demo.go](demo.go) 展示端到端的本地交付。[对照实验](docs/evals/refactor-1126-report.md) 记录了完整版诊断读取器在文件轮换和行边界上的行为，附独立合成夹具。可用 `go run . logs --lines 3 ./sample.log` 在自己的样本文件上运行同一读取器。

```bash
go build ./...
go vet ./...
go test -race -count=1 ./...
```

[开放客户端验证脚本](docs/evals/artifacts/verify-open.sh)与[本机原始输出](docs/evals/artifacts/open-client.log)包含构建、测试和真实示例。

展示站直接使用 HTML、CSS 和 JavaScript。可在仓库根执行 `python3 -m http.server 8080 --bind 127.0.0.1 --directory docs`，然后打开 `http://127.0.0.1:8080`。作为 GitHub Pages 使用时选择 `main` 的 `/docs` 目录即可。

代码采用 [MIT 许可证](LICENSE)。展示图片、海报及带声音的宣传片保留作者权利。
