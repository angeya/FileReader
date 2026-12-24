package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEBOM = []byte{0xFF, 0xFE}
	utf16BEBOM = []byte{0xFE, 0xFF}
	utf32LEBOM = []byte{0xFF, 0xFE, 0x00, 0x00}
	utf32BEBOM = []byte{0x00, 0x00, 0xFE, 0xFF}
)

// Options 控制文件读取和预处理的行为。
type Options struct {
	Encoding    string
	LineNumbers bool
	StartLine   int
	EndLine     int
	MaxBytes    int
	MaxLines    int
	JSON        bool
	Raw         bool
}

// Result 保存读取结果与元信息，便于 JSON 输出及后续扩展。
type Result struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Encoding  string `json:"encoding"`
	Lines     int    `json:"lines"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

// ReadFile 是工具的核心入口，按以下流水线处理文件：
// 读取字节 -> 编码识别与解码 -> 文本预处理 -> 组装结果。
// 后续要增加预处理能力（如去注释、压缩空白、脱敏），在 preprocess 中追加步骤即可。
func ReadFile(path string, opts Options) (*Result, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat file %q: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%q is a directory", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", path, err)
	}

	// --raw 模式只跳过文本规范化与二进制检测，仍按指定编码解码为 UTF-8。
	// 带 UTF-16/UTF-32 BOM 的文件虽含 NUL 字节，但仍属于文本。
	if !opts.Raw && !hasUnicodeBOM(data) && looksBinary(data) {
		return nil, fmt.Errorf("%q appears to be a binary file, use --raw to force reading", path)
	}

	text, encodingName, err := decode(data, opts.Encoding)
	if err != nil {
		return nil, fmt.Errorf("decode file %q: %w", path, err)
	}

	result := &Result{
		Path:     path,
		Size:     info.Size(),
		Encoding: encodingName,
	}

	if opts.Raw {
		result.Content = text
		result.Lines = countLines(text)
		return result, nil
	}

	content, totalLines, truncated, err := preprocess(text, opts)
	if err != nil {
		return nil, err
	}
	result.Content = content
	result.Lines = totalLines
	result.Truncated = truncated
	return result, nil
}

// decode 将原始字节按指定编码（auto 时自动识别）转换为 UTF-8 文本。
func decode(data []byte, encodingName string) (string, string, error) {
	name := strings.ToLower(strings.TrimSpace(encodingName))
	if name == "" || name == "auto" {
		return decodeAuto(data)
	}

	enc, err := lookupEncoding(name)
	if err != nil {
		return "", "", err
	}
	if enc == nil {
		return string(data), "utf-8", nil
	}
	decoded, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return "", "", err
	}
	return string(decoded), name, nil
}

// decodeAuto 依据 BOM 与字节合法性推断编码，优先支持 UTF-8 与中文常见编码。
func decodeAuto(data []byte) (string, string, error) {
	switch {
	case bytes.HasPrefix(data, utf32LEBOM):
		return decodeUTF32(data[len(utf32LEBOM):], binary.LittleEndian), "utf-32le", nil
	case bytes.HasPrefix(data, utf32BEBOM):
		return decodeUTF32(data[len(utf32BEBOM):], binary.BigEndian), "utf-32be", nil
	case bytes.HasPrefix(data, utf16LEBOM):
		return decodeUTF16(data[len(utf16LEBOM):], binary.LittleEndian), "utf-16le", nil
	case bytes.HasPrefix(data, utf16BEBOM):
		return decodeUTF16(data[len(utf16BEBOM):], binary.BigEndian), "utf-16be", nil
	}

	if bytes.HasPrefix(data, utf8BOM) || utf8.Valid(data) {
		return string(data), "utf-8", nil
	}

	// 这些编码的解码器会把非法字节替换为 U+FFFD，用替换字符作为匹配程度的判据。
	candidates := []struct {
		name string
		enc  encoding.Encoding
	}{
		{"gb18030", simplifiedchinese.GB18030},
		{"big5", traditionalchinese.Big5},
		{"shift_jis", japanese.ShiftJIS},
	}
	for _, c := range candidates {
		decoded, err := c.enc.NewDecoder().Bytes(data)
		if err == nil && !bytes.ContainsRune(decoded, utf8.RuneError) {
			return string(decoded), c.name, nil
		}
	}
	return string(data), "utf-8", nil
}

// lookupEncoding 把用户显式传入的编码名映射到 x/text 编码对象，nil 表示 UTF-8。
func lookupEncoding(name string) (encoding.Encoding, error) {
	switch name {
	case "utf-8", "utf8":
		return nil, nil
	case "gbk", "gb2312", "cp936":
		return simplifiedchinese.GBK, nil
	case "gb18030":
		return simplifiedchinese.GB18030, nil
	case "big5":
		return traditionalchinese.Big5, nil
	case "shift_jis", "sjis":
		return japanese.ShiftJIS, nil
	case "euc-jp":
		return japanese.EUCJP, nil
	case "latin1", "iso-8859-1":
		return charmap.ISO8859_1, nil
	default:
		return nil, fmt.Errorf("unsupported encoding %q", name)
	}
}

// decodeUTF16 将去掉 BOM 后的 UTF-16 字节转换为 UTF-8 字符串。
func decodeUTF16(data []byte, order binary.ByteOrder) string {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		units = append(units, order.Uint16(data[i:i+2]))
	}
	return string(utf16.Decode(units))
}

// decodeUTF32 将去掉 BOM 后的 UTF-32 字节转换为 UTF-8 字符串。
func decodeUTF32(data []byte, order binary.ByteOrder) string {
	var builder strings.Builder
	for i := 0; i+3 < len(data); i += 4 {
		r := rune(order.Uint32(data[i : i+4]))
		if r >= 0 && r <= utf8.MaxRune {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// hasUnicodeBOM 判断字节是否以 UTF-16/UTF-32 BOM 开头。
func hasUnicodeBOM(data []byte) bool {
	return bytes.HasPrefix(data, utf32LEBOM) ||
		bytes.HasPrefix(data, utf32BEBOM) ||
		bytes.HasPrefix(data, utf16LEBOM) ||
		bytes.HasPrefix(data, utf16BEBOM)
}

// preprocess 执行文本预处理：剥离 BOM、统一换行、按行切片、添加行号、限制输出体积。
func preprocess(text string, opts Options) (string, int, bool, error) {
	text = strings.TrimPrefix(text, string(utf8BOM))
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	totalLines := len(lines)

	start, end := 1, totalLines
	if opts.StartLine > 0 {
		start = opts.StartLine
	}
	if opts.EndLine > 0 {
		end = opts.EndLine
	}
	if end > totalLines {
		end = totalLines
	}
	if totalLines == 0 || start > totalLines {
		return "", totalLines, false, fmt.Errorf("start line %d out of range [1, %d]", start, totalLines)
	}
	if end < start {
		return "", totalLines, false, fmt.Errorf("end line %d is less than start line %d", end, start)
	}

	selected := lines[start-1 : end]
	truncated := opts.EndLine == 0 && end < totalLines
	if opts.MaxLines > 0 && len(selected) > opts.MaxLines {
		selected = selected[:opts.MaxLines]
		truncated = true
	}

	if opts.LineNumbers {
		width := len(strconv.Itoa(start + len(selected) - 1))
		for i := range selected {
			selected[i] = fmt.Sprintf("%*d\t%s", width, start+i, selected[i])
		}
	}

	content := strings.Join(selected, "\n")
	if opts.MaxBytes > 0 && len(content) > opts.MaxBytes {
		cut := opts.MaxBytes
		for cut > 0 && !utf8.RuneStart(content[cut]) {
			cut--
		}
		content = content[:cut]
		truncated = true
	}
	return content, totalLines, truncated, nil
}

// looksBinary 通过 NUL 字节和不可打印控制字符比例判断文件是否为二进制。
func looksBinary(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return true
	}
	if len(data) == 0 {
		return false
	}
	control := 0
	for _, b := range data {
		if b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f' && b != '\b' {
			control++
		}
	}
	return float64(control)/float64(len(data)) > 0.1
}

// countLines 统计文本行数，用于 --raw 模式。
func countLines(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}
