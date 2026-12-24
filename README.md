# fileReader

基于 Go 的文本文件读取命令行工具，面向 AI Agent 调用设计：文件内容（或 JSON）只输出到 stdout，诊断信息输出到 stderr，编码自动识别，避免大文件撑爆上下文。

## 构建

```bash
go build -o fileReader.exe .
```

将 `fileReader.exe` 所在目录加入 `PATH` 后，即可直接执行 `fileReader D:\codes\Main.java`。

## 用法

```bash
fileReader D:\codes\Main.java
fileReader -n --start 10 --end 50 D:\codes\Main.java
fileReader --json --max-bytes 8192 D:\codes\Main.java
```

| 选项 | 说明 |
| --- | --- |
| `-n`, `--line-numbers` | 为每行添加行号（制表符分隔） |
| `-s`, `--start` | 起始行号，从 1 开始（含） |
| `-e`, `--end` | 结束行号，从 1 开始（含） |
| `--max-lines` | 最大输出行数，超出时截断 |
| `--max-bytes` | 最大输出字节数，按 UTF-8 字符边界截断 |
| `--encoding` | `auto`（默认）/ `utf-8` / `gbk` / `gb18030` / `big5` / `shift_jis` / `latin1` |
| `--json` | 输出 `path`、`size`、`encoding`、`lines`、`truncated`、`content` |
| `--raw` | 原样输出，跳过 BOM 剥离、换行规范化、二进制检测及其他格式选项 |
| `-h`, `--help` | 显示帮助 |

## 输出约定

- stdout：纯文件内容（默认）或 JSON（--json），便于 AI Agent 直接解析。
- stderr：错误详情；退出码 `0` 成功、`1` 读取或解码失败、`2` 参数错误。
- 默认预处理：自动识别 UTF-8 / UTF-8 BOM / UTF-16 / UTF-32 / GB18030(GBK) / Big5 / Shift_JIS，剥离 UTF-8 BOM，统一 CRLF 为 LF，拒绝二进制文件。

## 扩展预处理

核心流水线在 `reader.go` 的 `ReadFile` 中，顺序为：读字节 → `decode`（编码识别与解码）→ `preprocess`（文本预处理）→ `Result`。后续要增加去注释、压缩空白、脱敏、提取符号表等预处理，直接在 `preprocess` 中追加步骤，并通过 `main.go` 注册对应命令行参数即可；`Result` 可继续增加字段供 `--json` 输出。

运行测试：`go test ./...`
