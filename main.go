package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const usage = `AgentSend Open · 本地文件交付客户端

  agentsend-open demo
  agentsend-open logs [--lines N] [--follow] 文件
  agentsend-open logs --last-error 文件
  agentsend-open [--home 目录] [--as 别名] tools
  agentsend-open [--home 目录] [--as 别名] call 工具名 [JSON对象]
  agentsend-open [--home 目录] [--as 别名] mcp
  agentsend-open --backend-bin /absolute/path/to/agentsend tools|call|mcp

本地选项支持环境变量 AGENTSEND_OPEN_HOME 和 AGENTSEND_OPEN_AS。详见 docs/client.md。
`

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func backendCommand(ctx context.Context, bin string) (*exec.Cmd, error) {
	if !filepath.IsAbs(bin) {
		return nil, errors.New("--backend-bin 需要可执行文件的绝对路径")
	}
	cmd := exec.CommandContext(ctx, bin, "mcp")
	cmd.Stderr = os.Stderr
	return cmd, nil
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("agentsend-open", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), usage) }
	home := flags.String("home", os.Getenv("AGENTSEND_OPEN_HOME"), "本地信箱目录")
	alias := flags.String("as", os.Getenv("AGENTSEND_OPEN_AS"), "本地别名")
	bin := flags.String("backend-bin", "", "通过指定的 AgentSend 完整客户端运行")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	args = flags.Args()
	if len(args) == 0 || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	if len(args) == 1 && args[0] == "demo" {
		if *bin != "" {
			return errors.New("demo 使用独立临时信箱，请移除 --backend-bin")
		}
		return runDemo(ctx, stdout)
	}
	action := args[0]
	if action == "logs" {
		if *bin != "" {
			return errors.New("logs 直接读取指定的本地文件，请移除 --backend-bin")
		}
		return showLogs(ctx, args[1:], stdout)
	}
	var params object
	switch action {
	case "call":
		if len(args) < 2 || len(args) > 3 {
			return errors.New("用法：call 工具名 [JSON对象]")
		}
		params = object{}
		if len(args) == 3 {
			if err := json.Unmarshal([]byte(args[2]), &params); err != nil {
				return err
			}
			if params == nil {
				return errors.New("工具参数需要 JSON 对象")
			}
		}
	case "tools", "mcp":
		if len(args) != 1 {
			return errors.New("此命令不接受位置参数")
		}
	default:
		return fmt.Errorf("未知命令 %q", action)
	}
	var transport mcp.Transport
	if *bin != "" {
		var localFlag bool
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "home" || f.Name == "as" {
				localFlag = true
			}
		})
		if localFlag {
			return errors.New("--backend-bin 与本地 --home / --as 不能合用")
		}
		cmd, err := backendCommand(ctx, *bin)
		if err != nil {
			return err
		}
		if action == "mcp" {
			cmd.Stdin = os.Stdin
			cmd.Stdout = stdout
			return cmd.Run()
		}
		transport = &mcp.CommandTransport{Command: cmd}
	} else {
		if *home == "" {
			config, err := os.UserConfigDir()
			if err != nil {
				return err
			}
			*home = filepath.Join(config, "AgentSend-Open")
		}
		if *alias == "" {
			*alias = "local"
		}
		box, err := openMailbox(ctx, *home, *alias)
		if err != nil {
			return err
		}
		defer box.db.Close()
		server := box.server()
		if action == "mcp" {
			return server.Run(ctx, &mcp.StdioTransport{})
		}
		serverSide, clientSide := mcp.NewInMemoryTransports()
		session, err := server.Connect(ctx, serverSide, nil)
		if err != nil {
			return err
		}
		defer session.Close()
		transport = clientSide
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "agentsend-open-cli", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	if action == "tools" {
		tools := []*mcp.Tool{}
		for tool, err := range session.Tools(ctx, nil) {
			if err != nil {
				return err
			}
			tools = append(tools, tool)
		}
		return printJSON(stdout, object{"tools": tools})
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: args[1], Arguments: params})
	if err != nil {
		return err
	}
	if result.IsError {
		msg := []string{}
		for _, part := range result.Content {
			if t, ok := part.(*mcp.TextContent); ok {
				msg = append(msg, t.Text)
			}
		}
		if len(msg) == 0 {
			return errors.New("工具执行失败")
		}
		return errors.New(strings.Join(msg, "\n"))
	}
	if result.StructuredContent != nil {
		return printJSON(stdout, result.StructuredContent)
	}
	return printJSON(stdout, result.Content)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
