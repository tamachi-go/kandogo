package safety

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/thermometer"
)

const (
	// maxConsecutiveFailures 読み取りがこの回数続けて使えなかったら止める
	//
	// 1 回の CRC エラーなどでは止めず、測る間隔（1 秒）で 3 秒続いたらプローブの外れや断線とみなす
	maxConsecutiveFailures = 3
	// sensorTimeout 使える読み取りがこの時間来なかったら止める
	//
	// 読み取り自体が返ってこない（Poller が結果を出さない）ときに備える
	// 測る間隔（1 秒）の 5 回分
	sensorTimeout = 5 * time.Second
	// maxStep 前回使えた値からこれより跳んだ読み取りは使わない
	//
	// 湯はフル出力でも 1℃/分未満（実測で室温付近 約 0.68℃/分）でしか上がらないので、数秒で 5℃ 変わることはない
	// DS18B20 が変換前に返す 85℃ などの誤った値で、上限や上昇率の判定が狂わないようにする
	maxStep = 5 * temperature.Degree
)

// probe 1 本のプローブの読み取りの追跡
type probe struct {
	// temp 最後に使えた値（hasTemp が false なら使わない）
	temp    temperature.MilliCelsius
	hasTemp bool
	// failures 続けて使えなかった回数（maxConsecutiveFailures で頭打ち）
	failures int
	// sinceOK 最後に使えた読み取りからの経過時間（sensorTimeout で頭打ち）
	sinceOK time.Duration
}

// wait 読み取りを待つ間に elapsed だけ時間が進んだ
func (p *probe) wait(elapsed time.Duration) {
	// Idle で読めないまま長く置かれても溢れないよう頭打ちにする
	p.sinceOK = min(p.sinceOK+elapsed, sensorTimeout)
}

// observe 読み取り r を取り込み、使えたら true を返す
//
// strict が false（Idle）のときは値の跳びを見ない（人が湯を足すなどで実際に跳ぶため）
func (p *probe) observe(r thermometer.Result, strict bool) bool {
	if r.Err != nil || (strict && p.jumped(r.Temp)) {
		p.failures = min(p.failures+1, maxConsecutiveFailures)
		return false
	}
	p.temp = r.Temp
	p.hasTemp = true
	p.failures = 0
	p.sinceOK = 0
	return true
}

// jumped t が前回使えた値から maxStep より離れているか
func (p *probe) jumped(t temperature.MilliCelsius) bool {
	if !p.hasTemp {
		return false
	}
	// int32 の差が溢れないよう int64 で比べる
	diff := int64(t) - int64(p.temp)
	return max(diff, -diff) > int64(maxStep)
}

// faulty 止めるほど読めない状態が続いているか
func (p *probe) faulty() bool {
	return p.failures >= maxConsecutiveFailures || p.sinceOK >= sensorTimeout
}

// usable 最後の読み取りが使えたか（ヒーターを ON にしてよい前提）
func (p *probe) usable() bool {
	return p.hasTemp && p.failures == 0
}

// reading 最後の読み取りが使えたらその値を返す（使えなかったらゼロ値）
func (p *probe) reading() Reading {
	if !p.usable() {
		return Reading{}
	}
	return Reading{Temp: p.temp, Valid: true}
}
