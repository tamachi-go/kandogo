package thermometer

import (
	"fmt"
	"time"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// conversionWait 変換を始めさせた時刻 startedAt から、読むまで待つ時間
//
// startedAt は start（CheckPower と ConvertAll）より前の時刻で、変換が始まるのは start が Convert T を送り終えたあと
// そこまでに 1-Wire のリセット 2 回・4 バイトの書き込み・1 ビットの読み取りがあり、time.Sleep に頼む待ちの合計で約 4ms かかる
// 約 4ms は待ちの下限で、TinyGo の Sleep とピンの設定は 1 回ごとに延びるので、実際はこれより長い
// 20ms はその延びを見込んだ余裕で、変換を終える前に読まないようにする
const conversionWait = ConversionTime + 20*time.Millisecond

// Result 1 つのセンサーから読んだ温度と、読めなかったときの理由
type Result struct {
	Temp temperature.MilliCelsius
	// Err nil 以外のときは Temp を使わない
	Err error
}

// Poller 変換を待つ間にブロックせず、温度を一定間隔で測り続ける
//
// 全センサーに変換を始めさせ、conversionWait 経ってから順に読む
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

// finish 変換を始めさせてから conversionWait 経っていたら全センサーを読む
func (p *Poller) finish(now time.Time) ([]Result, bool) {
	if now.Sub(p.startedAt) < conversionWait {
		return nil, false
	}
	p.converting = false
	for i, c := range p.sensors {
		t, err := Read(p.bus, c)
		p.results[i] = Result{Temp: t, Err: err}
	}
	return p.results, true
}
