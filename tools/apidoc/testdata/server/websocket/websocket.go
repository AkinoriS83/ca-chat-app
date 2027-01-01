// Package websocket は、テストのための、型と関数の形だけの写しである。
package websocket

import "net/http"

type StatusCode int

type Conn struct{}

func (*Conn) Close(StatusCode, string) error { return nil }

func (*Conn) Write([]byte) error { return nil }

func Accept(http.ResponseWriter, *http.Request, any) (*Conn, error) { return &Conn{}, nil }
