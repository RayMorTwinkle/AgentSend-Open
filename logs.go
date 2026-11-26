package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/RayMorTwinkle/AgentSend-Open/internal/logview"
)

func showLogs(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("logs", flag.ContinueOnError)
	lines := flags.Int("lines", 20, "读取末尾行数")
	follow := flags.Bool("follow", false, "继续读取后续追加的内容")
	lastError := flags.Bool("last-error", false, "查看窗口内最近一行错误")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("用法：logs [--lines N] [--follow] 或 logs --last-error，后接文件路径")
	}
	if *lines < 0 {
		return errors.New("--lines 需为非负数")
	}
	path := flags.Arg(0)
	if *lastError {
		if *follow {
			return errors.New("--last-error 与 --follow 不能合用")
		}
		line, err := logview.LastError(path)
		if err != nil {
			return err
		}
		if line != "" {
			_, err = fmt.Fprintln(stdout, line)
		}
		return err
	}
	return logview.Logs(ctx, stdout, path, *lines, *follow, 200*time.Millisecond)
}
