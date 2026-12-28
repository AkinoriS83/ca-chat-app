package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// required は、必ず指定する引数の、すべて。
func required() []string {
	return []string{
		"-pg-url", "postgres://chat@db:5432/chat",
		"-pg-password-file", "/run/secrets/pg_password",
		"-static", "/dist",
		"-allowed-host", "localhost",
		"-smtp-addr", "mail:1025",
		"-mail-from", "no-reply@localhost",
		"-app-url", "http://localhost:8080/",
	}
}

// 起動時の指定を、命令の引数から読む。待ち受けるアドレスの既定は、自分自身を指すアドレスである。
func TestParseOptions(t *testing.T) {
	var usage bytes.Buffer
	opts, err := parseOptions(required(), &usage)
	if err != nil {
		t.Fatal(err)
	}
	want := options{
		addr:           "127.0.0.1:8080",
		pgURL:          "postgres://chat@db:5432/chat",
		pgPasswordFile: "/run/secrets/pg_password",
		static:         "/dist",
		allowedHost:    "localhost",
		smtpAddr:       "mail:1025",
		mailFrom:       "no-reply@localhost",
		appURL:         "http://localhost:8080/",
	}
	if opts != want {
		t.Errorf("指定が違う: got %+v, want %+v", opts, want)
	}
	if usage.Len() != 0 {
		t.Errorf("使い方を書いた: %s", usage.String())
	}

	opts, err = parseOptions(append([]string{"-addr", "0.0.0.0:8080"}, required()...), &usage)
	if err != nil || opts.addr != "0.0.0.0:8080" {
		t.Errorf("-addr を、読めない: %+v %v", opts, err)
	}
	opts, err = parseOptions(append(required(), "-app-url", "https://chat.example/app/"), &usage)
	if err != nil || opts.appURL != "https://chat.example/app/" {
		t.Errorf("https の -app-url を、読めない: %+v %v", opts, err)
	}
}

// 必ず指定する引数がない場合と、読めない引数がある場合は、理由と、使い方を書いて、失敗する。
func TestParseOptionsRejects(t *testing.T) {
	cases := map[string][]string{
		"引数がない":    nil,
		"名前のない引数":  append(required(), "extra"),
		"知らない引数":   append(required(), "-unknown", "x"),
		"-addr が空": append(required(), "-addr", ""),
		"値のない引数":   append(required(), "-addr"),
		// アプリを開くアドレスは、断片を、後ろに付けられる形に限る。
		"-app-url に、http がない":   append(required(), "-app-url", "localhost:8080/"),
		"-app-url が、ほかの方式":      append(required(), "-app-url", "ftp://localhost/"),
		"-app-url に、断片がある":      append(required(), "-app-url", "http://localhost:8080/#a"),
		"-app-url に、空の断片がある":    append(required(), "-app-url", "http://localhost:8080/#"),
		"-app-url に、問い合わせがある":   append(required(), "-app-url", "http://localhost:8080/?a=b"),
		"-app-url に、空の問い合わせがある": append(required(), "-app-url", "http://localhost:8080/?"),
	}
	// 必ず指定する引数を、1つずつ欠く。
	all := required()
	for i := 0; i < len(all); i += 2 {
		args := append(append([]string{}, all[:i]...), all[i+2:]...)
		cases[all[i]+" がない"] = args
		empty := append([]string{}, all...)
		empty[i+1] = ""
		cases[all[i]+" が空"] = empty
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			var usage bytes.Buffer
			if _, err := parseOptions(args, &usage); err == nil {
				t.Fatalf("受け付けた")
			}
			if !strings.Contains(usage.String(), "-allowed-host") {
				t.Errorf("使い方を、書いていない: %s", usage.String())
			}
		})
	}
}

// パスワードのファイルは、末尾の改行を除いて読む。エラーの文面に、内容を含めない。
func TestReadPassword(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	for name, content := range map[string]string{"改行なし": "p4ss", "改行あり": "p4ss\n", "CRLF": "p4ss\r\n"} {
		got, err := readPassword(write(name, content))
		if err != nil || got != "p4ss" {
			t.Errorf("%s: got %q %v", name, got, err)
		}
	}
	if _, err := readPassword(write("空", "\n")); err == nil {
		t.Errorf("空のファイルを、受け付けた")
	}
	if _, err := readPassword(filepath.Join(dir, "ない")); err == nil {
		t.Errorf("ないファイルを、受け付けた")
	}
}
