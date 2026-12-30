package usecase

import (
	"context"
	"testing"
	"time"
)

// 切り離した処理は、呼び出した側を待たせず、渡した文脈が終わった後も、続く。Wait は、終わりを待つ(ADR-0013)。
func TestDetached(t *testing.T) {
	type key struct{}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "値"))
	release := make(chan struct{})
	var d Detached
	var ended error
	var value any
	d.Go(ctx, func(ctx context.Context) {
		<-release
		ended, value = ctx.Err(), ctx.Value(key{})
	})
	cancel()

	waited := make(chan struct{})
	go func() {
		defer close(waited)
		d.Wait()
	}()
	select {
	case <-waited:
		t.Fatal("処理の終わりを、待たなかった")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-waited
	if ended != nil || value != "値" {
		t.Errorf("渡された文脈が違う: %v %v", ended, value)
	}
	// 動いている処理がなければ、待たない。
	d.Wait()
}
