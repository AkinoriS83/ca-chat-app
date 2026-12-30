package usecase

import (
	"context"
	"sync"
)

// Detached は、要求の処理から切り離した処理を動かす(ADR-0013)。ゼロ値で、使える。使い始めた後に、写さない。
//
// 切り離した処理が呼んでよいのは、案内を送る操作と、記録だけである。保管の操作と、計数は、切り離さず、応答の前に行う
// (ADR-0013「帰結」)。
type Detached struct {
	running sync.WaitGroup
}

// Go は、task を、並行に動かし、待たずに戻る。task には、ctx から、中断だけを外した文脈を渡す。
// 要求が終わった後と、中断された後も、続けさせるためである。失敗は、task が、記録する。
func (d *Detached) Go(ctx context.Context, task func(ctx context.Context)) {
	ctx = context.WithoutCancel(ctx)
	d.running.Go(func() { task(ctx) })
}

// Wait は、それまでに始めた処理が、すべて終わるまで待つ。
func (d *Detached) Wait() { d.running.Wait() }
