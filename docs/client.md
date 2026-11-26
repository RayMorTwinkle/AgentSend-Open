# 客户端手册

在同一台机器上，Alice 可以把文件交给尚未启动的 Bob。两者用不同别名打开同一个本地信箱。Bob 稍后审批并指定落盘位置，Alice 凭交付编号查询结果。终端与 MCP 宿主使用同一套工具。

## 第一次运行

在仓库根目录执行以下命令。编译需要 Go 1.25 或更新版本，首次获取 Go 模块需要网络。编译完成的二进制可在本机离线运行。

```sh
go build -o agentsend-open .
./agentsend-open demo
```

演示会在临时目录写一封交接笔记，完成投递、审批、下载，并把源文件和落盘文件逐字节比较。输出包含两份 SHA-256、交付编号和按时间倒序排列的回执。临时信箱随演示结束清理。

## 两个别名，一次文件交付

以下命令适用于 macOS / Linux 终端。示例使用 Python 3 从 JSON 中提取当次运行产生的编号。

```sh
AGENTSEND_OPEN_BIN="$PWD/agentsend-open"
export AGENTSEND_OPEN_HOME="$(mktemp -d)"
printf '%s\n' '明天的会议从十点开始。' > "$AGENTSEND_OPEN_HOME/note.txt"
cd "$AGENTSEND_OPEN_HOME"
```

在同一个终端继续。下面的命令会将下载结果写入刚建好的临时目录。

```sh
id=$("$AGENTSEND_OPEN_BIN" --as alice call send_file '{"path":"note.txt","to":"bob"}' |
     python3 -c 'import json,sys; print(json.load(sys.stdin)["delivery_id"])')
"$AGENTSEND_OPEN_BIN" --as bob call list_pending
"$AGENTSEND_OPEN_BIN" --as bob call approve_transfer "{\"id\":\"$id\"}"
"$AGENTSEND_OPEN_BIN" --as bob call download_file "{\"ref\":\"$id\",\"out_path\":\"received.txt\"}"
"$AGENTSEND_OPEN_BIN" --as alice call check_receipts "{\"delivery_id\":\"$id\"}"
cmp note.txt received.txt
```

也可以用 `--home <目录>` 指定信箱位置。未设置时使用操作系统用户配置目录下的 `AgentSend-Open`。别名可通过 `--as` 或 `AGENTSEND_OPEN_AS` 设置，默认值为 `local`。所有选项放在子命令前面。

## 连接 MCP 宿主

构建一次二进制，然后把下面的命令、参数填入支持 stdio 的宿主。替换两个绝对路径。给另一个宿主配置同一信箱目录和不同别名即可发起交付。

```json
{
  "mcpServers": {
    "agentsend-local": {
      "command": "/absolute/path/to/agentsend-open",
      "args": ["--home", "/absolute/path/to/shared-inbox", "--as", "bob", "mcp"]
    }
  }
}
```

`agentsend-open tools` 打印每个工具的参数 schema。宿主可通过 `tools/list` 发现工具，通过 `tools/call` 调用。成功响应提供结构化 JSON 和文本副本，业务错误使用 MCP 的 `isError`。CLI 的业务错误写入标准错误流，并返回非零退出码。

| 工具 | 本地输入 | 调用效果 |
| --- | --- | --- |
| `whoami` | 空对象 | 查看别名、后端与待审批件数 |
| `send_file` | `path`、`to`，可选 `message` | 登记普通文件，返回 `delivery_id`；收件人可稍后启动 |
| `list_pending` | 空对象 | 枚举本别名待审批的交付 |
| `approve_transfer` | `id` | 将待审批交付标记为 `approved` |
| `reject_transfer` | `id`，可选 `reason` | 拒绝交付，在历史中记录原因 |
| `check_inbox` | 空对象 | 查看待审批及已批准、尚待下载的交付 |
| `download_file` | `ref`、`out_path` | 校验数据，写到文件或已有目录；成功后记录 `downloaded` |
| `get_status` | `delivery_id` | 发件或收件别名查询当前状态 |
| `check_receipts` | 可选 `delivery_id`、`limit` | 查看本地操作历史，内容含操作者和状态，默认最近 50 条 |
| `list_peers` | 空对象 | 列出已在此信箱中使用过的别名 |
| `create_upload_request` | 可选 `note`、`ttl` | 创建一次性投递凭单；让发送方将响应的 `ref` 填到 `send_file.to` |
| `create_link` | `path`，可选 `message`、`ttl` | 创建一次性取件凭单；让领取方将响应的 `ref` 填到 `download_file.ref` |

凭单的引用以 `local-upload:` 或 `local-pickup:` 开头，只在当前信箱内解析，可直接粘贴进终端或 MCP 参数。默认期限 600 秒，可通过 `ttl` 指定 1 至 86400 秒。上传凭单在投递事务成功时消费，取件凭单在成功下载时消费。终端可直接尝试：

```sh
"$AGENTSEND_OPEN_BIN" --as bob call create_upload_request '{"note":"请提交讲义","ttl":900}'
"$AGENTSEND_OPEN_BIN" --as alice call create_link '{"path":"note.txt","ttl":300}'
```

## 启用已有的完整客户端

如果本机已安装并配置完整 AgentSend CLI，可显式指定其可执行文件。本工具会启动该程序的 `mcp` 子命令，用标准 MCP 发现实际工具和参数。完整客户端自行处理其账户和传输路由。该模式的网络能力、字段和运行条件以所选二进制为准。

```sh
agentsend-open --backend-bin /absolute/path/to/agentsend tools
agentsend-open --backend-bin /absolute/path/to/agentsend call list_peers '{}'
```

MCP 宿主也可把参数改成 `["--backend-bin", "/absolute/path/to/agentsend", "mcp"]` 以转接完整客户端的标准输入输出。默认本地体验独立运行。切换后端时，请给调用方使用对应后端返回的参数 schema 和交付编号。

## 数据位置与操作边界

- 本地信箱将交付元数据、文件内容和历史记录保存在指定目录的 `mailbox.sqlite`。别名用于协作分工；拥有该目录访问权限的人可以读取文件并选择任意别名。请把信箱放在可信用户的本地磁盘上。
- 定向交付经历 `pending → approved → downloaded`，收件人也可从 `pending` 进入 `rejected`。文件按 256 KiB 分块存入一个 SQLite 事务，发送进程失败时事务回滚。SQLite 同时只允许一个写入事务，大文件可能延迟其他写入。
- 下载先在目标目录写临时文件、核对长度和 SHA-256，再以硬链接发布到指定路径。目标文件系统须支持硬链接。相同内容可安全重试，不同内容会返回冲突并保留原文件。输出目录须事先建好。
- 凭单到期或一次性消费控制后续领取。数据库保留历史及文件内容，用户可按自己的数据保留要求管理整个本地工作目录。本地回执记录此信箱观察到的状态变更，SHA-256 用于验证落盘内容。数据以明文存储；端到端加密和跨设备传输由另行安装的完整客户端提供。

## 从指定文本查看交付日志

`logs` 接受一个明确的文件路径，可以单独用于调试。下面的例子只读取自己刚写入的样本：

```sh
printf '%s\n' 'INFO send' 'ERROR receiver busy' 'INFO retry' > sample.log
agentsend-open logs --lines 2 sample.log
agentsend-open logs --last-error sample.log
agentsend-open logs --lines 2 --follow sample.log
```

跟随模式中按 Ctrl-C 退出。该命令与主仓服务命令使用同一份日志读取实现，MCP 工具列表保持专注于文件交付。
