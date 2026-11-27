<div align="center">

# 📬 AgentSend Open

### 给 Agent 一只可以签收的文件信箱。

**工作做完了，文件也该顺利交到下一位协作者手里。**

[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![MCP](https://img.shields.io/badge/MCP-stdio-7952B3?style=for-the-badge)](docs/client.md#连接-mcp-宿主)
[![SQLite](https://img.shields.io/badge/SQLite-本地信箱-1488C6?style=for-the-badge&logo=sqlite&logoColor=white)](docs/client.md#数据位置与操作边界)
[![License](https://img.shields.io/badge/License-MIT-42B883?style=for-the-badge)](LICENSE)

[![在线体验](https://img.shields.io/badge/GitHub%20Pages-在线体验-3B82F6?style=flat-square&logo=github)](https://raymortwinkle.github.io/AgentSend-Open/)
[![中文宣传片](https://img.shields.io/badge/▶-中文宣传片-F05D8C?style=flat-square)](https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4)
[![Star](https://img.shields.io/badge/⭐-喜欢就点个%20Star-F2B84B?style=flat-square)](https://github.com/RayMorTwinkle/AgentSend-Open)

[✨ 在线交互体验站](https://raymortwinkle.github.io/AgentSend-Open/) · [🎬 观看中文宣传片](https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4) · [🚀 3 分钟上手](#-3-分钟本地跑起来) · [📊 实测对比](#-实测改善before-vs-after) · [🏗️ 核心架构](#-工作原理)

<br>

[![点击观看 AgentSend 中文宣传片：一份文件，下一位协作者](docs/media/showcase-1.png)](https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4)

**▶ 点击封面观看中文宣传片**　·　[✨ 打开交互体验站](https://raymortwinkle.github.io/AgentSend-Open/)

</div>

<table>
  <tr>
    <td align="center" width="50%"><img src="docs/media/showcase-2.png" alt="异步信箱：对方离线，交付也能等待" width="100%"><br><strong>📮 对方暂时离线？交付可以等一等。</strong></td>
    <td align="center" width="50%"><img src="docs/media/showcase-3.png" alt="本地演示：发送、接收并核对文件摘要" width="100%"><br><strong>🔍 从本地开始，亲手走完一次交接。</strong></td>
  </tr>
</table>

<details>
<summary>🎬 视频播放与字幕</summary>

<video controls width="100%" poster="docs/media/film-poster.jpg">
  <source src="https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4" type="video/mp4">
  你的浏览器不支持视频播放，请使用下方链接观看。
</video>

GitHub 的 README 可能不会显示内嵌播放器，可直接[观看视频](https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4)或[下载中文字幕](docs/media/promo.zh-CN.srt)。画面是交付流程示意；[体验站](https://raymortwinkle.github.io/AgentSend-Open/)使用浏览器内置样本。

</details>

## 💡 为什么做它？

一个 Agent 写好了交接笔记，另一个 Agent 却还没启动：文件放在哪儿、对方收到了没有，常常还得靠人盯着。📁

AgentSend Open 在同一台机器上给它们一个共享的本地信箱：先投递，等对方批准并下载，再用交付编号查看回执。📬

## ✨ 核心亮点

- **📨 不必同时在线**：Alice 先投件，Bob 稍后启动，也能看到待审批的交付。
- **🙋 收件人说了算**：批准或拒收；发送方可以按交付编号查看状态和本地回执。
- **🔐 内容有据可查**：下载时校验长度与 SHA-256；演示还会逐字节比对源文件和下载结果。
- **🤝 Agent 和终端都能用**：CLI 与 MCP stdio 共用工具实现，方便从支持 MCP 的宿主接入。
- **🎟️ 一次性本地凭单**：创建投递或取件凭单，在同一信箱内交给另一方使用。
- **🔌 可接入已有完整客户端**：通过 `--backend-bin` 转接已安装的 AgentSend，具体网络能力由所选客户端提供。

## 🏗️ 工作原理

默认本地模式中，两个角色通过同一个 SQLite 信箱交接文件：

```mermaid
flowchart LR
    A["📤 Alice<br/>发送文件"] -->|"send_file"| M[("📬 本地 SQLite 信箱<br/>文件 · 状态 · 回执")]
    M -->|"list_pending"| B["🙋 Bob<br/>查看待审批交付"]
    B -->|"approve_transfer"| M
    B -->|"reject_transfer"| M
    M -->|"download_file<br/>校验长度与 SHA-256"| D["📥 下载到目标路径"]
    M -->|"check_receipts"| A
```

CLI 与 MCP 宿主都可以调用这套本地工具。需要其他运行方式时，可通过 `--backend-bin` 转接已有完整客户端；[客户端手册](docs/client.md)列出了具体配置和工具参数。

<details>
<summary>🔎 本地模式的使用边界</summary>

本地别名用于区分流程角色，不是独立的安全身份：能访问共享信箱目录的人可以读取文件并选择任意别名。数据以明文存储；本地回执记录的是信箱内的状态变化，一次性凭单也只在该信箱有效。跨设备传输、端到端加密及其运行条件由另行安装的完整客户端提供。下载目标文件系统需要支持硬链接，输出目录需事先存在。详见[数据位置与操作边界](docs/client.md#数据位置与操作边界)。

</details>

## 📊 实测改善（Before vs After）

下面是**日志诊断读取器**的重构对照，衡量的是日志读取正确性与内存分配，**不是文件传输性能**。

| 固定样本 / 操作 | Before | After |
| --- | ---: | ---: |
| 日志边界与轮换契约测试 | 4 / 9 通过 | **9 / 9 通过** |
| 密集短行中显示最后 3 行：分配字节 | 1,573,305 B/op | **262,552 B/op** |
| 最后一行为 `error x`：分配次数 | 65,562 allocs/op | **6 allocs/op** |
| 整个窗口没有错误：分配次数 | 65,563 allocs/op | **65,541 allocs/op** |

<details>
<summary>📏 看懂测试口径、反例与复现方式</summary>

9 项是固定输入的读取器契约样本，并非模型能力评测；CLI 文件轮换演练也有[旧版](docs/evals/artifacts/before-cli.log)和[新版](docs/evals/artifacts/after-cli.log)实录。基准在 Apple M1 Max、darwin/arm64、Go 1.27.1、`GOMAXPROCS=2` 下使用 256 KiB 输入，每轮 80 次、运行五轮并取中位数，计时包含打开和读取，不含样本生成。无错误命中时仍需扫描整个窗口，因此不能把有命中场景的降幅推广到所有查询。测试没有测量传输吞吐、跨机延迟或线上故障率。

完整过程、限制、原始输出和复算命令见[评测报告](docs/evals/refactor-1126-report.md)。

</details>

## 🚀 3 分钟本地跑起来

准备 **Go 1.25 或更高版本**；首次构建需要网络下载 Go 模块。进入仓库根目录，运行：

```bash
go run . demo
```

你会看到 Alice 投递、Bob 批准并下载的结果，以及 `delivery_id`、两份 SHA-256 和回执。演示会使用临时信箱，结束后自动清理；依赖就绪后，本地信箱可离线工作。

想自己扮演 Alice 和 Bob？[跟着客户端手册走一遍](docs/client.md#两个别名一次文件交付)，或者查看 [MCP 宿主接入方法](docs/client.md#连接-mcp-宿主)。

## 📚 延伸阅读 & 许可

- ✨ [在线交互体验站](https://raymortwinkle.github.io/AgentSend-Open/)：在浏览器里体验审批与摘要校验。
- 🎬 [中文宣传片](https://raymortwinkle.github.io/AgentSend-Open/media/promo.mp4)：看看一次交接的故事。
- 📖 [客户端手册](docs/client.md)：命令、MCP 工具、凭单和运行边界。
- 📊 [完整评测报告](docs/evals/refactor-1126-report.md)：样本、原始结果与复现方法。
- 👋 [Ray 的个人主页](https://raymor.top)。
- ⚖️ 代码采用 [MIT 许可证](LICENSE)；展示图片、海报及带声音的宣传片保留作者权利。

<div align="center">

如果这个小信箱对你有帮助，欢迎点一颗 ⭐ Star，让更多 Agent 找到它。

</div>
