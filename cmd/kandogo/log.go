package main

import (
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/telemetry"
)

// serialLog loop.Log をシリアル（println）に出す
//
// println は USB CDC（machine.Serial）に書き、送信バッファ（TinyGo 0.45 で 512 バイト）に空きができるまで戻らない
// ホストの DTR も RTS も立っていないとき（ポートを開いていない）は書かずに捨てるので止まらないが、
// 立ったままホストが受け取らなくなると（開いたまま USB を抜く・PC のスリープなど）、バッファが埋まった時点でメインループが止まる
// USB を抜いて止まるのは、今の基板のように 24V 側から 5V を給電し、抜いても動き続けるとき
// そうなるとゲートは最後の状態のまま残り、board.WatchdogTimeout（3 秒）でチップごとリセットされる
// アプリがポートを開いたまま読まないだけなら、macOS では CDC のドライバーが受け取り続け、少なくとも数分は止まらなかった
// Linux では確かめていないが、tty のバッファが埋まるとドライバーが受け取りを止めるので、読まないままだと止まって 3 秒でリセットされうる
// ポートを閉じた（DTR も RTS も落ちた）あとの書き込みは捨てるので、閉じたときに書きかけだった行は途切れる
// 閉じたときにバッファに入っていた分は残り、次に開いたときに出ることがある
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
