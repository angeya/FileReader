# fileReader

基于 Go 的纯文本文件读写命令行工具，面向 AI Agent 调用设计：读取时内容（或 JSON）只输出到 stdout，写入时内容来自 stdin 或 `--content`，诊断信息始终走 stderr，编码自动识别，避免大文件撑爆上下文。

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

type note.txt | fileReader write D:\codes\out.txt
fileReader write --content "hello" D:\codes\out.txt
fileReader write --append D:\codes\out.txt < more.txt
fileReader write --encoding gbk --create-dirs D:\codes\gbk.txt < content.txt
```

选项可以放在文件路径前或后，支持 `read` / `write` 子命令；省略子命令时默认执行读取（兼容 0.0.1 用法）。

### 读取选项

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

### 写入选项

| 选项 | 说明 |
| --- | --- |
| `--content <文本>` | 直接指定写入内容；不指定时从 stdin 读取 UTF-8 文本 |
| `-a`, `--append` | 追加到文件末尾，而非覆盖 |
| `--encoding` | `utf-8`（默认）/ `gbk` / `gb18030` / `big5` / `shift_jis` / `latin1` |
| `--create-dirs` | 自动创建不存在的父目录 |
| `--bom` | 写入 UTF-8 BOM（仅 UTF-8 可用） |
| `--lf` | 将 CRLF 统一为 LF |
| `--json` | 输出 `path`、`bytes`、`encoding`、`append`、`created` |

写入仅接受纯文本：拒绝含 NUL 字节或过多控制字符的二进制内容，输入必须是合法 UTF-8。转换为非 UTF-8 编码时，目标编码无法表示的字符会被替换为 `?`。

## 输出约定

- stdout：读取时输出文件内容或 JSON；写入时输出 `wrote <path> (<n> bytes)` 或 JSON。
- stderr：错误详情；退出码 `0` 成功、`1` 读写/解码失败、`2` 参数错误。
- 读取默认预处理：自动识别 UTF-8 / UTF-8 BOM / UTF-16 / UTF-32 / GB18030(GBK) / Big5 / Shift_JIS，剥离 UTF-8 BOM，统一 CRLF 为 LF，拒绝二进制文件。

PowerShell 5.1 通过管道传入中文时，建议先设置 `$OutputEncoding = [Text.Encoding]::UTF8`，避免管道按系统默认编码转换。

## 扩展预处理

- 读取流水线在 `reader.go` 的 `ReadFile`：读字节 → `decode` → `preprocess` → `Result`。
- 写入流水线在 `writer.go` 的 `WriteFile`：校验纯文本 → 换行规范化 → `encodeText` → 写文件。
- 后续增加去注释、压缩空白、脱敏、格式化等处理，在对应流水线中追加步骤，并在 `main.go` 注册参数即可。

运行测试：`go test ./...`
