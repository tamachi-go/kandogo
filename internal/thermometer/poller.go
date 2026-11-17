package thermometer

import (
	"fmt"
	"time"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// Result 1 つのセンサーから読んだ温度と、読めなかったときの理由
type Result struct {
	Temp temperature.MilliCelsius
	// Err nil 以外のときは Temp を使わない
	Err error
}

// Poller 変換を待つ間にブロックせず、温度を一定間隔で測り続ける
//
// 全センサーに変換を始めさせ、ConversionTime 経ってから順に読む
// メインループから毎回 Poll を呼ぶ前提で、ブロックするのは 1-Wire で読み書きしている間だけ
type Poller struct {
	bus     Bus
	sensors []romcode.Code
	// interval 変換を始める間隔
	interval time.Duration
	results  []Result
	// converting 変換を始めさせて、まだ読んでいない
	converting bool
	// startedAt 最後に変換を始めさせた（または失敗した）時刻で、ゼロ値ならまだ一度も始めていない
	startedAt time.Time
}

// NewPoller bus 上の sensors を interval ごとに測る Poller を返す
//
// interval が ConversionTime より短いときは ConversionTime にする
func NewPoller(bus Bus, interval time.Duration, sensors ...romcode.Code) *Poller {
	return &Poller{
		bus:      bus,
		sensors:  sensors,
		interval: max(interval, ConversionTime),
		results:  make([]Result, len(sensors)),
	}
}

// Poll 時刻 now に呼ばれ、測り終えたときだけ sensors と同じ順の Result と true を返す
//
// 変換を始めさせられなかったときも、全センサーをそのエラーにして返す
// 返したスライスは次の Poll で上書きされる（毎回アロケーションしないため）
func (p *Poller) Poll(now time.Time) ([]Result, bool) {
	if p.converting {
		return p.finish(now)
	}
	if !p.startedAt.IsZero() && now.Sub(p.startedAt) < p.interval {
		return nil, false
	}
	p.startedAt = now
	if err := p.start(); err != nil {
		for i := range p.results {
			p.results[i] = Result{Err: err}
		}
		return p.results, true
	}
	p.converting = true
	return nil, false
}

// start 寄生電源のセンサーがないことを確かめてから、全センサーに変換を始めさせる
//
// 寄生電源のセンサーがあると変換中にバスが Low に張り付くので、変換させない
func (p *Poller) start() error {
	if err := CheckPower(p.bus); err != nil {
		return fmt.Errorf("power: %w", err)
	}
	if err := ConvertAll(p.bus); err != nil {
		return fmt.Errorf("convert: %w", err)
	}
	return nil
}

// finish 変換を始めてから ConversionTime 経っていたら全センサーを読む
func (p *Poller) finish(now time.Time) ([]Result, bool) {
	if now.Sub(p.startedAt) < ConversionTime {
		return nil, false
	}
	p.converting = false
	for i, c := range p.sensors {
		t, err := Read(p.bus, c)
		p.results[i] = Result{Temp: t, Err: err}
	}
	return p.results, true
}
