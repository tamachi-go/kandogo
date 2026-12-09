package main

import (
	"machine"
	"time"

	"tinygo.org/x/drivers/onewire"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/thermometer"
)

// DS18B20 プローブの ROM コード（cmd/thermo が出す 16 進数）
//
// プローブを交換したらここを直す（cmd/thermo で新しい ROM コードを読み、片方を手で温めてどちらか見分ける）
const (
	// waterProbeROM 水マスの湯に入れるプローブ
	waterProbeROM = "28a3d02000000035"
	// sakeProbeROM 酒タンポの酒に入れるプローブ
	sakeProbeROM = "285e981200000095"
)

// measureInterval 温度を測る間隔（変換に thermometer.ConversionTime かかる）
const measureInterval = time.Second

// NewPoller に渡すプローブの並び（Poll の結果も同じ並び）
const (
	waterIndex = iota
	sakeIndex
)

// probes 水温と酒温のプローブを、メインループを止めずに測る
//
// 読み取りの検証（跳んだ値や続けて読めないこと）は internal/safety が行うので、ここでは結果をそのまま渡す
type probes struct {
	poller *thermometer.Poller
	// water / sake 最後に測った結果（読めなかったら Err が nil 以外）
	water thermometer.Result
	sake  thermometer.Result
}

// newProbes pin の 1-Wire バス上の水温・酒温のプローブを測る probes を返す
func newProbes(pin machine.Pin) *probes {
	bus := onewire.New(pin)
	water := parseROM(waterProbeROM)
	sake := parseROM(sakeProbeROM)
	return &probes{poller: thermometer.NewPoller(&bus, measureInterval, water, sake)}
}

// Poll 時刻 now に呼ばれ、測り終えたら water と sake を更新して true を返す
//
// 変換を待つ間はブロックしない
// 読めなかった理由はここでは出さず、loop がゲートを出してから Report で出す
func (p *probes) Poll(now time.Time) bool {
	results, ok := p.poller.Poll(now)
	if !ok {
		return false
	}
	p.water = results[waterIndex]
	p.sake = results[sakeIndex]
	return true
}

// Report 最後に測った結果のうち、読めなかったものの理由をシリアルに出す
func (p *probes) Report() {
	report("water", p.water)
	report("sake", p.sake)
}

// report r が読めなかったときは理由をシリアルに出す
func report(name string, r thermometer.Result) {
	if r.Err != nil {
		println(name, "probe:", r.Err.Error())
	}
}

// Sake 最後に測った酒温の結果を返す
func (p *probes) Sake() thermometer.Result {
	return p.sake
}

// Water 最後に測った水温の結果を返す
func (p *probes) Water() thermometer.Result {
	return p.water
}

// parseROM 16 進数の ROM コード s を検証して返す（定数の書き間違いは CRC で気づく）
func parseROM(s string) romcode.Code {
	c, err := romcode.ParseDS18B20Hex(s)
	if err != nil {
		halt("probe rom "+s, err)
	}
	return c
}
