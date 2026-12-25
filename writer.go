package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// WriteOptions 控制文本文件写入的行为。
type WriteOptions struct {
	Encoding   string
	Content    string
	Append     bool
	CreateDirs bool
	BOM        bool
	LF         bool
	JSON       bool
}

// WriteResult 保存写入结果与元信息，便于 JSON 输出及后续扩展。
type WriteResult struct {
	Path     string `json:"path"`
	Bytes    int    `json:"bytes"`
	Encoding string `json:"encoding"`
	Append   bool   `json:"append"`
	Created  bool   `json:"created"`
}

// WriteFile 将纯文本内容写入指定文件，是写入功能的入口。
// 流水线为：校验纯文本 -> 换行规范化 -> 目标编码转换 -> 写入文件。
// 后续要增加预处理（如格式化、脱敏、行尾处理），在编码转换前追加步骤即可。
func WriteFile(path string, data []byte, opts WriteOptions) (*WriteResult, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("input is not valid UTF-8 text")
	}
	if looksBinary(data) {
		return nil, fmt.Errorf("refusing to write binary content (NUL or excessive control bytes detected)")
	}

	encodingName := strings.ToLower(strings.TrimSpace(opts.Encoding))
	if encodingName == "" {
		encodingName = "utf-8"
	}
	if opts.BOM && encodingName != "utf-8" && encodingName != "utf8" {
		return nil, fmt.Errorf("--bom is only supported with utf-8 encoding")
	}

	// 输入统一按无 BOM 的 UTF-8 文本处理，再由 --bom 决定是否输出 BOM。
	data = bytes.TrimPrefix(data, utf8BOM)
	if opts.LF {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}

	output, err := encodeText(data, encodingName)
	if err != nil {
		return nil, err
	}
	if opts.BOM {
		output = append(append([]byte{}, utf8BOM...), output...)
	}

	_, statErr := os.Stat(path)
	created := os.IsNotExist(statErr)
	if opts.CreateDirs {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create parent directories for %q: %w", path, err)
		}
	}

	flags := os.O_CREATE | os.O_WRONLY
	if opts.Append {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}

	file, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open file %q: %w", path, err)
	}
	defer file.Close()

	written, err := file.Write(output)
	if err != nil {
		return nil, fmt.Errorf("write file %q: %w", path, err)
	}
	return &WriteResult{
		Path:     path,
		Bytes:    written,
		Encoding: encodingName,
		Append:   opts.Append,
		Created:  created,
	}, nil
}

// encodeText 将 UTF-8 文本转换为目标编码的字节；utf-8 直接返回原字节。
func encodeText(data []byte, encodingName string) ([]byte, error) {
	enc, err := lookupEncoding(encodingName)
	if err != nil {
		return nil, err
	}
	if enc == nil {
		return data, nil
	}
	encoded, err := enc.NewEncoder().Bytes(data)
	if err != nil {
		return nil, fmt.Errorf("encode text as %s: %w", encodingName, err)
	}
	return encoded, nil
}
