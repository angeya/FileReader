package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usageText = `fileReader - 读取文本文件内容，供 AI Agent 调用

用法:
  fileReader [选项] <文件路径>

示例:
  fileReader D:\codes\Main.java
  fileReader -n --start 10 --end 50 D:\codes\Main.java
  fileReader --json --max-bytes 8192 D:\codes\Main.java

选项:
  -n, --line-numbers      为每行添加行号
  -s, --start <行号>      起始行（从 1 开始，含）
  -e, --end <行号>        结束行（从 1 开始，含）
  --max-lines <行数>      最大输出行数，0 表示不限制
  --max-bytes <字节数>    最大输出字节数，0 表示不限制
  --encoding <编码>       文件编码：auto(默认)/utf-8/gbk/gb18030/big5/shift_jis/latin1
  --json                  以 JSON 输出内容与元信息（path/size/encoding/lines/truncated/content）
  --raw                   原样输出，跳过 BOM 剥离、换行规范化、二进制检测与其他格式选项
  -h, --help              显示帮助

输出约定:
  文件内容或 JSON 写入 stdout；错误信息写入 stderr。
  退出码: 0 成功，1 读取/解码失败，2 参数错误。
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run 解析命令行参数并执行读取，返回进程退出码。
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fileReader", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts Options
	fs.BoolVar(&opts.LineNumbers, "line-numbers", false, "为每行添加行号")
	fs.BoolVar(&opts.LineNumbers, "n", false, "为每行添加行号（简写）")
	fs.IntVar(&opts.StartLine, "start", 0, "起始行号（从 1 开始，含）")
	fs.IntVar(&opts.StartLine, "s", 0, "起始行号（简写）")
	fs.IntVar(&opts.EndLine, "end", 0, "结束行号（从 1 开始，含）")
	fs.IntVar(&opts.EndLine, "e", 0, "结束行号（简写）")
	fs.IntVar(&opts.MaxLines, "max-lines", 0, "最大输出行数，0 表示不限制")
	fs.IntVar(&opts.MaxBytes, "max-bytes", 0, "最大输出字节数，0 表示不限制")
	fs.StringVar(&opts.Encoding, "encoding", "auto", "文件编码")
	fs.BoolVar(&opts.JSON, "json", false, "以 JSON 格式输出")
	fs.BoolVar(&opts.Raw, "raw", false, "原样输出")
	fs.Usage = func() {
		fmt.Fprint(stderr, usageText)
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)
			return 0
		}
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "fileReader: 需要且仅需要指定一个文件路径")
		fmt.Fprint(stderr, usageText)
		return 2
	}
	if opts.StartLine < 0 || opts.EndLine < 0 || opts.MaxLines < 0 || opts.MaxBytes < 0 {
		fmt.Fprintln(stderr, "fileReader: 行号与限制值不能为负数")
		return 2
	}

	result, err := ReadFile(fs.Arg(0), opts)
	if err != nil {
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 1
	}

	if opts.JSON {
		encoded, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "fileReader: marshal json: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, string(encoded))
		return 0
	}

	if result.Content != "" {
		fmt.Fprintln(stdout, result.Content)
	}
	return 0
}
