package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// writeTempFile 在测试临时目录创建文件并返回路径。
func writeTempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}

func TestReadFileBasicAndCRLF(t *testing.T) {
	path := writeTempFile(t, "Main.java", []byte("package com.example;\r\npublic class Main {}\r\n"))
	result, err := ReadFile(path, Options{Encoding: "auto"})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	want := "package com.example;\npublic class Main {}"
	if result.Content != want {
		t.Fatalf("content = %q, want %q", result.Content, want)
	}
	if result.Lines != 2 || result.Encoding != "utf-8" || result.Truncated {
		t.Fatalf("unexpected metadata: %+v", result)
	}
}

func TestBOMAndLineNumbers(t *testing.T) {
	data := append(append([]byte{}, utf8BOM...), []byte("line1\nline2\nline3\n")...)
	path := writeTempFile(t, "bom.txt", data)

	result, err := ReadFile(path, Options{Encoding: "auto", LineNumbers: true, StartLine: 2, EndLine: 3})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	want := "2\tline2\n3\tline3"
	if result.Content != want {
		t.Fatalf("content = %q, want %q", result.Content, want)
	}
	if result.Lines != 3 {
		t.Fatalf("total lines = %d, want 3", result.Lines)
	}
}

func TestMaxLinesAndMaxBytes(t *testing.T) {
	path := writeTempFile(t, "lines.txt", []byte("一\n二\n三\n四\n"))

	result, err := ReadFile(path, Options{Encoding: "auto", MaxLines: 2})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Content != "一\n二" || !result.Truncated {
		t.Fatalf("content = %q, truncated = %v", result.Content, result.Truncated)
	}

	result, err = ReadFile(path, Options{Encoding: "auto", MaxBytes: 5})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Content != "一\n" || !result.Truncated {
		t.Fatalf("max-bytes content = %q, truncated = %v", result.Content, result.Truncated)
	}
	if !utf8.ValidString(result.Content) {
		t.Fatalf("max-bytes cut inside rune: %q", result.Content)
	}
}

func TestAutoDetectGBK(t *testing.T) {
	encoded, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("中文内容第一行\n第二行"))
	if err != nil {
		t.Fatalf("encode GBK: %v", err)
	}
	path := writeTempFile(t, "gbk.txt", encoded)

	result, err := ReadFile(path, Options{Encoding: "auto"})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Encoding != "gb18030" || result.Content != "中文内容第一行\n第二行" {
		t.Fatalf("encoding = %s, content = %q", result.Encoding, result.Content)
	}
}

func TestAutoDetectUTF16LE(t *testing.T) {
	units := utf16.Encode([]rune("hello 世界"))
	var body bytes.Buffer
	for _, u := range units {
		if err := binary.Write(&body, binary.LittleEndian, u); err != nil {
			t.Fatalf("write utf16: %v", err)
		}
	}
	data := append(append([]byte{}, utf16LEBOM...), body.Bytes()...)
	path := writeTempFile(t, "utf16le.txt", data)

	result, err := ReadFile(path, Options{Encoding: "auto"})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Encoding != "utf-16le" || result.Content != "hello 世界" {
		t.Fatalf("encoding = %s, content = %q", result.Encoding, result.Content)
	}
}

func TestBinaryRejectedUnlessRaw(t *testing.T) {
	path := writeTempFile(t, "bin.dat", []byte{0x00, 0x01, 0x02, 0x03})
	if _, err := ReadFile(path, Options{Encoding: "auto"}); err == nil {
		t.Fatal("expected binary file error")
	}
	result, err := ReadFile(path, Options{Encoding: "auto", Raw: true})
	if err != nil {
		t.Fatalf("raw read: %v", err)
	}
	if len(result.Content) != 4 {
		t.Fatalf("raw content length = %d", len(result.Content))
	}
}

func TestRawKeepsBOMAndCRLF(t *testing.T) {
	data := append(append([]byte{}, utf8BOM...), []byte("a\r\nb")...)
	path := writeTempFile(t, "raw.txt", data)
	result, err := ReadFile(path, Options{Encoding: "auto", Raw: true})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Content != string(data) {
		t.Fatalf("raw content = %q", result.Content)
	}
}

func TestRunJSONAndErrors(t *testing.T) {
	path := writeTempFile(t, "demo.java", []byte("class A {}\nclass B {}\n"))

	var stdout, stderr bytes.Buffer
	code := run([]string{"--json", "-n", path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	var result Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid json %q: %v", stdout.String(), err)
	}
	if result.Content != "1\tclass A {}\n2\tclass B {}" || result.Lines != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{path + ".not-exist"}, &stdout, &stderr); code != 1 || stdout.Len() != 0 {
		t.Fatalf("missing file: exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{}, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "需要且仅需要指定一个文件路径") {
		t.Fatalf("missing arg: exit = %d, stderr = %q", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "用法:") {
		t.Fatalf("help: exit = %d, stdout = %q", code, stdout.String())
	}
}
