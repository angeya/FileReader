package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestWriteFromStdinAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	var stdout, stderr bytes.Buffer
	code := runWithStdin([]string{"write", path}, strings.NewReader("第一行\n第二行\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "wrote ") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	result, err := ReadFile(path, Options{Encoding: "auto"})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Content != "第一行\n第二行" {
		t.Fatalf("content = %q", result.Content)
	}
}

func TestWriteOverwriteAppendAndFlagsAfterPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.txt")
	var stdout, stderr bytes.Buffer
	if code := runWithStdin([]string{"write", "--content", "A\n", path}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("write A: exit = %d, stderr = %s", code, stderr.String())
	}
	if code := runWithStdin([]string{"write", path, "--append", "--content", "B\n"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("append B: exit = %d, stderr = %s", code, stderr.String())
	}
	result, err := ReadFile(path, Options{Encoding: "auto"})
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if result.Content != "A\nB" {
		t.Fatalf("content = %q, want %q", result.Content, "A\nB")
	}
	if code := runWithStdin([]string{"write", path, "--content", "C"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("overwrite C: exit = %d, stderr = %s", code, stderr.String())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "C" {
		t.Fatalf("overwrite result = %q, err = %v", string(data), err)
	}
}

func TestWriteCreateDirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", "file.txt")
	var stdout, stderr bytes.Buffer
	code := runWithStdin([]string{"write", "--create-dirs", "--content", "ok", path}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "ok" {
		t.Fatalf("file = %q, err = %v", string(data), err)
	}
}

func TestWriteEncodingBOMAndLF(t *testing.T) {
	dir := t.TempDir()
	gbkPath := filepath.Join(dir, "gbk.txt")
	var stdout, stderr bytes.Buffer
	code := runWithStdin([]string{"write", "--encoding", "gbk", "--content", "中文", gbkPath}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("gbk write: exit = %d, stderr = %s", code, stderr.String())
	}
	raw, err := os.ReadFile(gbkPath)
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if err != nil || string(decoded) != "中文" {
		t.Fatalf("decoded = %q, err = %v", string(decoded), err)
	}
	result, err := ReadFile(gbkPath, Options{Encoding: "auto"})
	if err != nil || !strings.Contains(result.Encoding, "gb") || result.Content != "中文" {
		t.Fatalf("auto read = %+v, err = %v", result, err)
	}

	bomPath := filepath.Join(dir, "bom.txt")
	code = runWithStdin([]string{"write", "--bom", "--lf", "--content", "a\r\nb", bomPath}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("bom write: exit = %d, stderr = %s", code, stderr.String())
	}
	raw, err = os.ReadFile(bomPath)
	if err != nil || !bytes.HasPrefix(raw, utf8BOM) || string(raw[len(utf8BOM):]) != "a\nb" {
		t.Fatalf("bom/lf raw = %q, err = %v", raw, err)
	}
}

func TestWriteRejectsBinaryAndJSONOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin.txt")
	var stdout, stderr bytes.Buffer
	code := runWithStdin([]string{"write", path}, bytes.NewReader([]byte{0x00, 0x01, 0x02}), &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "binary") {
		t.Fatalf("binary write: exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = runWithStdin([]string{"write", "--json", "--content", "hello", path}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("json write: exit = %d, stderr = %s", code, stderr.String())
	}
	var result WriteResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid json: %q, err = %v", stdout.String(), err)
	}
	if result.Bytes != 5 || !result.Created || result.Encoding != "utf-8" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestWriteEmptyContentFlagDoesNotReadStdin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.txt")
	var stdout, stderr bytes.Buffer
	code := runWithStdin([]string{"write", "--content", "", path}, strings.NewReader("should not be used"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("file = %q, err = %v", string(data), err)
	}
}
