package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// options は、起動時の指定。
type options struct {
	// addr は、待ち受けるアドレスと、ポート。
	addr string
	// pgURL は、保管先の、接続の指定。パスワードを、含めない。
	pgURL string
	// pgPasswordFile は、パスワードのファイルの場所。
	pgPasswordFile string
	// static は、端末の配布物の置き場所。
	static string
	// allowedHost は、受け付ける名前(CMN-03)。ポートを、含めない。
	allowedHost string
	// smtpAddr は、案内の送り先の、名前とポート。
	smtpAddr string
	// mailFrom は、案内の、差出人のアドレス。
	mailFrom string
	// appURL は、アプリを開くアドレス。案内の行き先の先頭になる。
	appURL string
}

// defaultAddr は、待ち受けるアドレスの既定。開発者の端末の、自分自身を指すアドレスである(SEC-2)。
const defaultAddr = "127.0.0.1:8080"

// parseOptions は、命令の引数から、起動時の指定を読む。読めない場合は、理由と、使い方を、usage に書く。
func parseOptions(args []string, usage io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	flags.SetOutput(usage)
	flags.StringVar(&opts.addr, "addr", defaultAddr, "待ち受けるアドレスと、ポート")
	flags.StringVar(&opts.pgURL, "pg-url", "", "保管先の、接続の指定。パスワードを、含めない(必ず指定する)")
	flags.StringVar(&opts.pgPasswordFile, "pg-password-file", "", "パスワードのファイルの場所(必ず指定する)")
	flags.StringVar(&opts.static, "static", "", "端末の配布物の置き場所(必ず指定する)")
	flags.StringVar(&opts.allowedHost, "allowed-host", "", "受け付ける名前。ポートを、含めない(必ず指定する)")
	flags.StringVar(&opts.smtpAddr, "smtp-addr", "", "案内の送り先の、名前とポート(必ず指定する)")
	flags.StringVar(&opts.mailFrom, "mail-from", "", "案内の、差出人のアドレス(必ず指定する)")
	flags.StringVar(&opts.appURL, "app-url", "", "アプリを開くアドレス。http:// か https:// で始まり、断片と、問い合わせを、含まない(必ず指定する)")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}

	var err error
	switch {
	case flags.NArg() > 0:
		err = errors.New("名前のない引数は、受け付けない")
	case opts.addr == "":
		err = errors.New("-addr に、値がない")
	case opts.pgURL == "":
		err = errors.New("-pg-url を、指定していない")
	case opts.pgPasswordFile == "":
		err = errors.New("-pg-password-file を、指定していない")
	case opts.static == "":
		err = errors.New("-static を、指定していない")
	case opts.allowedHost == "":
		err = errors.New("-allowed-host を、指定していない")
	case opts.smtpAddr == "":
		err = errors.New("-smtp-addr を、指定していない")
	case opts.mailFrom == "":
		err = errors.New("-mail-from を、指定していない")
	case opts.appURL == "":
		err = errors.New("-app-url を、指定していない")
	case !validAppURL(opts.appURL):
		err = errors.New("-app-url が、http:// か https:// で始まらないか、断片か、問い合わせを含む")
	}
	if err != nil {
		_, _ = fmt.Fprintln(usage, err)
		flags.Usage()
		return options{}, err
	}
	return opts, nil
}

// validAppURL は、確認のための資格を、断片として、後ろに付けられる形であるかを返す。
func validAppURL(raw string) bool {
	return (strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")) && !strings.ContainsAny(raw, "#?")
}
