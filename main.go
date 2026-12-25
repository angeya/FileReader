package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usageText = `fileReader - 文本文件读写命令行工具，供 AI Agent 调用

用法:
  fileReader [读选项] <文件路径>                 读取文件内容（默认）
  fileReader read [读选项] <文件路径>            读取文件内容
  fileReader write [写选项] <文件路径>           写入纯文本内容（内容来自 stdin 或 --content）

读取示例:
  fileReader D:\codes\Main.java
  fileReader -n --start 10 --end 50 D:\codes\Main.java
  fileReader --json --max-bytes 8192 D:\codes\Main.java

写入示例:
  type note.txt | fileReader write D:\codes\out.txt
  fileReader write --content "hello" D:\codes\out.txt
  fileReader write --append D:\codes\out.txt < more.txt
  fileReader write --encoding gbk --create-dirs D:\codes\gbk.txt < content.txt

读取选项:
  -n, --line-numbers      为每行添加行号
  -s, --start <行号>      起始行号（从 1 开始，含）
  -e, --end <行号>        结束行号（从 1 开始，含）
  --max-lines <行数>      最大输出行数，0 表示不限制
  --max-bytes <字节数>    最大输出字节数，0 表示不限制
  --encoding <编码>       读取编码：auto(默认)/utf-8/gbk/gb18030/big5/shift_jis/latin1
  --json                  以 JSON 输出内容与元信息
  --raw                   原样输出，跳过 BOM 剥离、换行规范化、二进制检测与其他格式选项

写入选项:
  --content <文本>        直接指定写入内容；不指定时从 stdin 读取
  -a, --append            追加到文件末尾，而非覆盖
  --encoding <编码>       写入编码：utf-8(默认)/gbk/gb18030/big5/shift_jis/latin1
  --create-dirs           自动创建不存在的父目录
  --bom                   写入 UTF-8 BOM
  --lf                    将 CRLF 统一为 LF
  --json                  以 JSON 输出写入结果

通用:
  -h, --help              显示帮助

输出约定:
  读取时文件内容或 JSON 写入 stdout；写入时输出写入摘要；错误信息始终写入 stderr。
  退出码: 0 成功，1 读写/解码失败，2 参数错误。
`

// valueFlags 记录需要额外取值的选项名，供参数重排使用。
var valueFlags = map[string]bool{
	"start": true, "s": true,
	"end": true, "e": true,
	"max-lines": true, "max-bytes": true,
	"encoding": true, "content": true,
}

func main() {
	os.Exit(runWithStdin(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run 使用标准输入执行命令行，主要供测试调用。
func run(args []string, stdout, stderr io.Writer) int {
	return runWithStdin(args, os.Stdin, stdout, stderr)
}

// runWithStdin 解析命令行参数并执行读写，返回进程退出码。
func runWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fileReader", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var readOpts Options
	var writeOpts WriteOptions
	fs.BoolVar(&readOpts.LineNumbers, "line-numbers", false, "为每行添加行号")
	fs.BoolVar(&readOpts.LineNumbers, "n", false, "为每行添加行号（简写）")
	fs.IntVar(&readOpts.StartLine, "start", 0, "起始行号（从 1 开始，含）")
	fs.IntVar(&readOpts.StartLine, "s", 0, "起始行号（简写）")
	fs.IntVar(&readOpts.EndLine, "end", 0, "结束行号（从 1 开始，含）")
	fs.IntVar(&readOpts.EndLine, "e", 0, "结束行号（简写）")
	fs.IntVar(&readOpts.MaxLines, "max-lines", 0, "最大输出行数，0 表示不限制")
	fs.IntVar(&readOpts.MaxBytes, "max-bytes", 0, "最大输出字节数，0 表示不限制")
	fs.StringVar(&readOpts.Encoding, "encoding", "auto", "编码")
	fs.BoolVar(&readOpts.JSON, "json", false, "以 JSON 格式输出")
	fs.BoolVar(&readOpts.Raw, "raw", false, "原样输出")
	fs.StringVar(&writeOpts.Content, "content", "", "写入内容")
	fs.BoolVar(&writeOpts.Append, "append", false, "追加写入")
	fs.BoolVar(&writeOpts.Append, "a", false, "追加写入（简写）")
	fs.BoolVar(&writeOpts.CreateDirs, "create-dirs", false, "自动创建父目录")
	fs.BoolVar(&writeOpts.BOM, "bom", false, "写入 UTF-8 BOM")
	fs.BoolVar(&writeOpts.LF, "lf", false, "换行统一为 LF")
	fs.Usage = func() {
		fmt.Fprint(stderr, usageText)
	}

	flagArgs, posArgs, err := splitArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 2
	}
	if err := fs.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)
			return 0
		}
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 2
	}

	mode := "read"
	if len(posArgs) > 0 && (posArgs[0] == "read" || posArgs[0] == "write") {
		mode = posArgs[0]
		posArgs = posArgs[1:]
	}
	if len(posArgs) != 1 {
		fmt.Fprintln(stderr, "fileReader: 需要且仅需要指定一个文件路径")
		fmt.Fprint(stderr, usageText)
		return 2
	}
	path := posArgs[0]

	if mode == "write" {
		return runWrite(path, stdin, stdout, stderr, readOpts, writeOpts, fs)
	}

	if readOpts.StartLine < 0 || readOpts.EndLine < 0 || readOpts.MaxLines < 0 || readOpts.MaxBytes < 0 {
		fmt.Fprintln(stderr, "fileReader: 行号与限制值不能为负数")
		return 2
	}
	result, err := ReadFile(path, readOpts)
	if err != nil {
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 1
	}
	if readOpts.JSON {
		if code := printJSON(result, stdout, stderr); code != 0 {
			return code
		}
		return 0
	}
	if result.Content != "" {
		fmt.Fprintln(stdout, result.Content)
	}
	return 0
}

// runWrite 处理写入子命令，内容来自 --content 或标准输入。
func runWrite(path string, stdin io.Reader, stdout, stderr io.Writer,
	readOpts Options, writeOpts WriteOptions, fs *flag.FlagSet) int {
	contentSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "content" {
			contentSet = true
		}
	})

	var data []byte
	if contentSet {
		data = []byte(writeOpts.Content)
	} else {
		var err error
		data, err = io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "fileReader: read stdin: %v\n", err)
			return 1
		}
	}

	writeOpts.JSON = readOpts.JSON
	writeOpts.Encoding = readOpts.Encoding
	if writeOpts.Encoding == "" || strings.EqualFold(writeOpts.Encoding, "auto") {
		writeOpts.Encoding = "utf-8"
	}

	result, err := WriteFile(path, data, writeOpts)
	if err != nil {
		fmt.Fprintf(stderr, "fileReader: %v\n", err)
		return 1
	}
	if writeOpts.JSON {
		return printJSON(result, stdout, stderr)
	}
	fmt.Fprintf(stdout, "wrote %s (%d bytes)\n", result.Path, result.Bytes)
	return 0
}

// printJSON 将结果以缩进 JSON 输出到 stdout。
func printJSON(value interface{}, stdout, stderr io.Writer) int {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "fileReader: marshal json: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, string(encoded))
	return 0
}

// splitArgs 分离选项与位置参数，使选项可以出现在文件路径之后。
func splitArgs(args []string) (flagArgs, posArgs []string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagArgs = append(flagArgs, arg)
			name := strings.TrimLeft(arg, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
			} else if valueFlags[name] {
				if i+1 >= len(args) {
					return nil, nil, fmt.Errorf("flag --%s requires a value", name)
				}
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		posArgs = append(posArgs, arg)
	}
	return flagArgs, posArgs, nil
}
