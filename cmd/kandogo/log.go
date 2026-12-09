package main

import (
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/telemetry"
)

// serialLog loop.Log をシリアル（println）に出す
//
// println は USB CDC（machine.Serial）に書き、送信バッファ（TinyGo 0.45 で 512 バイト）に空きができるまで戻らない
// ホストの DTR も RTS も立っていないとき（ポートを開いていない）は書かずに捨てるので止まらないが、
// 立ったままホストが読まないとき（ポートを開いたまま読まない、など）はバッファが埋まった時点でメインループが止まる
// 開いたままケーブルを抜いても同じになる（今の基板のように 24V 側から 5V を給電し、USB を抜いても動き続けるとき）
// そうなるとゲートは最後の状態のまま残り、board.WatchdogTimeout（3 秒）でチップごとリセットされる
// ウォッチドッグのタイムアウトより前にホストがポートを閉じれば（DTR も RTS も落ちれば）、まだバッファに入れていない残りの文字を捨てて戻る（バッファに入った分は残り、次に開いたときに出ることがある）
// cmd/kandogo のほかの println（probes.go・sound.go など）も同じ
//
// loop.Runner.Step はゲートを出してからシリアルに書くので、止めると決めたループで詰まったときはゲートを OFF にしてある
// 加熱中・保温中でゲートを ON にしたループで詰まれば、上のとおりウォッチドッグのリセットまで最大 3 秒 ON のまま残る
type serialLog struct{}

// Event msg を 1 行で出す
func (*serialLog) Event(msg string) {
	println(msg)
}

// Stopped 止めた理由 reason を 1 行で出す
func (*serialLog) Stopped(reason safety.Reason) {
	println("stopped:", reason.String())
}

// Record r を logfmt の 1 行で出す（形式は telemetry.Record.Line）
func (*serialLog) Record(r telemetry.Record) {
	println(r.Line())
}
