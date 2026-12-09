// Package loop 熱燗マシンのメインループ 1 周分（入力を読み、操作画面・安全判定・ヒーター制御を進め、出力に出す）
//
// 機器は呼び出し側（cmd/kandogo）が interface を満たす具体型で渡すので、machine に依存せずホストでテストできる
// ウォッチドッグへの書き込みとループの間隔は呼び出し側が受け持つ
package loop

import (
	"fmt"
	"time"

	"github.com/tamachi-go/kandogo/internal/debounce"
	"github.com/tamachi-go/kandogo/internal/eta"
	"github.com/tamachi-go/kandogo/internal/heater"
	"github.com/tamachi-go/kandogo/internal/notify"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/screen"
	"github.com/tamachi-go/kandogo/internal/telemetry"
	"github.com/tamachi-go/kandogo/internal/thermometer"
	"github.com/tamachi-go/kandogo/internal/timeprop"
	"github.com/tamachi-go/kandogo/internal/ui"
)

// Gate ヒーターの MOSFET のゲート
type Gate interface {
	// Set on なら ON（High）、そうでなければ OFF（Low）にする
	Set(on bool)
}

// Encoder 回したクリック数を貯めておくエンコーダー
type Encoder interface {
	// Take 前回の Take から回したクリック数（時計回りが正）を返して 0 に戻す
	Take() int
}

// Button チャタリングを除いた決定ボタン
type Button interface {
	// Update 時刻 now の入力を読み、押下状態が確定して変わったときだけ Change と true を返す
	Update(now time.Time) (debounce.Change, bool)
	// Active 確定している押下状態を返す（押されていたら true）
	Active() bool
}

// Probes 水温と酒温のプローブ
type Probes interface {
	// Poll 時刻 now に呼ばれ、測り終えたら true を返す（変換を待つ間はブロックしない）
	Poll(now time.Time) bool
	// Water 最後に測った水温の結果を返す
	Water() thermometer.Result
	// Sake 最後に測った酒温の結果を返す
	Sake() thermometer.Result
	// Report 最後に測り終えた結果のうち、読めなかったものの理由を出す（Poll が true を返したループで、ゲートを出してから呼ぶ）
	Report()
}

// Display 画面
type Display interface {
	// Due 時刻 now に画面を組み立て直すかを返す（true を返したら Show を呼ぶ）
	Due(now time.Time) bool
	// Show 時刻 now に lines を出す
	Show(now time.Time, lines screen.Lines)
}

// Log 制御の調整と不具合の調査のための記録（シリアルなどに出す）
type Log interface {
	// Event 操作で起きたこと msg を出す
	Event(msg string)
	// Stopped safety が理由 reason で止めたことを出す
	Stopped(reason safety.Reason)
	// Record 測り終えた回の状態 r を出す
	Record(r telemetry.Record)
}

// Devices Runner が使う機器
//
// 毎ループ interface に入れ直さないよう、ここに入れたまま使い続ける（値の型はポインタで入れるとヒープに確保し直さない）
// Button・Probes・Display だけは interface ではなく型パラメータで受け取る
// これらの具体型は time.Time を持つので、interface に入れると TinyGo が型情報として time.Time のメソッド（String から時刻の書式やタイムゾーンの読み込みまで）を残し、
// 呼ばないコードでフラッシュが約 15KB 増えるため
type Devices[B Button, P Probes, D Display] struct {
	Gate    Gate
	Sounds  notify.Sounds
	Light   notify.Light
	Encoder Encoder
	Button  B
	Probes  P
	Display D
	Log     Log
}

// Log.Event に渡す出来事
const (
	eventFaultCleared    = "fault cleared"
	eventHoldingExtended = "holding extended"
)

// Runner 機器と、操作画面・安全判定・ヒーター制御をつなぎ、メインループを 1 周ずつ進める
//
// 排他しないので goroutine 間で共有しない
type Runner[B Button, P Probes, D Display] struct {
	dev     Devices[B, P, D]
	driver  *heater.Driver
	panel   *ui.Machine
	monitor safety.Monitor
	// estimator 加熱中の酒温から目標に届くまでの残り時間を見積もる
	//
	// 止めても記録は消さない（同じ目標で短く止めて加熱し直したときは続きから見積もり、古い記録は eta.Estimator が捨てる）
	estimator eta.Estimator
	// duty 前のループからこのループまでゲートを動かしていた出力率（safety に渡す）
	duty timeprop.Permille
	// start 起動した時刻（記録の経過時間の起点）
	start time.Time
}

// New 時刻 now に起動し、dev を使い、ヒーターを周期 heaterPeriod の時間比例で動かす Runner を返す
//
// dev.Gate は OFF にしてから渡す
// heaterPeriod が 0 以下ならエラーを返す
func New[B Button, P Probes, D Display](
	dev Devices[B, P, D], heaterPeriod time.Duration, now time.Time,
) (*Runner[B, P, D], error) {
	driver, err := heater.New(heaterPeriod)
	if err != nil {
		return nil, fmt.Errorf("loop: %w", err)
	}
	return &Runner[B, P, D]{
		dev:    dev,
		driver: driver,
		panel:  ui.New(dev.Button.Active()),
		duty:   timeprop.Off,
		start:  now,
	}, nil
}

// NotifyRestart 前回の運転がウォッチドッグのリセットで途切れたことを、停止の画面と異常音で知らせる
func (r *Runner[B, P, D]) NotifyRestart() {
	notify.Perform(r.panel.Stop(ui.Fault{Watchdog: true}, r.dev.Button.Active()), false, r.dev.Sounds, r.dev.Light)
}

// Step 時刻 now のメインループ 1 周分
//
// ゲートはここで毎回出し直すので、ループの間隔は時間比例の周期より十分短くする
// 呼ばなくなるとゲートは最後の状態のまま残る（cmd/kandogo が動かすウォッチドッグが board.WatchdogTimeout の 3 秒でチップごとリセットして OFF に戻す）
//
// 安全のため、次の順番を崩さない
//  1. 操作（ClearFault）→ monitor.Reset を monitor.Update より前に呼ぶ
//     後に呼ぶと、このループの判定（止める理由）を Reset で消してしまい、異常のまま加熱を許す判定をヒーターに渡し得る
//  2. monitor.Update → React（Stop で状態を Stopped にする）→ 状態を読み直してから driver.Update
//     driver は止める理由があれば状態によらず OFF にするので、ここは driver の判定との二重の守り
//     React より前に読んだ状態を使うと、driver の判定が崩れたときに止めたループで加熱中のままヒーターを決めることになる
//  3. driver には同じループの status を渡す（前のループの判定だと、止めた直後の 1 周だけゲートが ON に残り得る）
//  4. Gate.Set を、Log・Probes.Report・notify（Sounds・Light）・Display より前に呼ぶ
//     cmd/kandogo では Log・Probes.Report と音を捨てたときの println がシリアルに、Display が I2C に書き、送信が空くまで戻らないものがある
//     Log などを Gate.Set より先に呼ぶと、そこで詰まったときに、止めると決めたループでゲートが前の状態（ON のこともある）のままウォッチドッグのリセットまで残り得る
//     Light（PWM のレジスタに書くだけで待たない）も notify でまとめて後ろに置く
func (r *Runner[B, P, D]) Step(now time.Time) {
	r.panel.RotateBy(r.dev.Encoder.Take())

	// ui の前提（Update → Button → Tick）に従う
	var action ui.Action
	if change, ok := r.dev.Button.Update(now); ok {
		action |= r.panel.Button(change)
	}
	action |= r.panel.Tick(now)
	// 確かめたら、このループの判定から最初からやり直す（順番 1: Update より前に呼ぶ）
	cleared := action.Has(ui.ClearFault)
	if cleared {
		r.monitor.Reset()
	}
	// 延長できるかは前のループの判定（保温中か・止めていないか）で決まる
	extended := action.Has(ui.ExtendHolding) && r.monitor.ExtendHolding()

	measured := r.dev.Probes.Poll(now)
	status := r.monitor.Update(safety.Input{
		Now:      now,
		Phase:    r.panel.State().Phase(),
		Duty:     r.duty,
		Measured: measured,
		Water:    r.dev.Probes.Water(),
		Sake:     r.dev.Probes.Sake(),
	})
	// 順番 2: 止める理由があればここで Stopped にする
	reacted, stopped := r.panel.React(status, measured, r.dev.Button.Active(), now)
	action |= reacted

	// ヒーターは Action のエッジではなく、このループの状態と判定から毎回決める（止めたループですぐ OFF になる）
	// 順番 2・3: React のあとの状態を読み直し、同じループの status を渡す
	// Running を誤って常に true にしても、Idle では safety が HeatAllowed=false を返すので出力は変わらない（二重の守り）
	out := r.driver.Update(heater.Input{
		Now:      now,
		Running:  r.panel.State().Phase() != safety.Idle,
		Status:   status,
		Measured: measured,
		Target:   r.panel.Selected().Target,
	})
	r.dev.Gate.Set(out.On)
	r.duty = out.Duty

	// 順番 4: ここから先は、シリアルや I2C に書いて待つことがある
	r.log(cleared, extended, measured, stopped, status.Reason)
	if measured {
		r.record(now, out, status)
		r.estimate(now, status)
	}

	notify.Perform(action, extended, r.dev.Sounds, r.dev.Light)
	if r.dev.Display.Due(now) {
		left, leftKnown := r.estimator.Left(now)
		r.dev.Display.Show(now, screen.Render(screen.NewView(r.panel, status, left, leftKnown, now)))
	}
}

// log このループで起きたことを、起きた順に記録する（止めた理由 reason は stopped のときだけ出す）
func (r *Runner[B, P, D]) log(cleared, extended, measured, stopped bool, reason safety.Reason) {
	if cleared {
		r.dev.Log.Event(eventFaultCleared)
	}
	if extended {
		r.dev.Log.Event(eventHoldingExtended)
	}
	if measured {
		r.dev.Probes.Report()
	}
	if stopped {
		r.dev.Log.Stopped(reason)
	}
}

// estimate 測り終えた回の酒温・水温 status を、加熱中なら残り時間の見積もりに渡す（読めなかった温度は渡さない）
func (r *Runner[B, P, D]) estimate(now time.Time, status safety.Status) {
	if r.panel.State() != ui.Heating || !status.Sake.Valid || !status.Water.Valid {
		return
	}
	r.estimator.Add(now, r.panel.Selected().Target, status.Sake.Temp, status.Water.Temp)
}

// record 測り終えた回の状態を、制御の調整のために記録する（形式は telemetry.Record.Line）
func (r *Runner[B, P, D]) record(now time.Time, out heater.Output, status safety.Status) {
	setpoint, aiming := r.driver.WaterSetpoint()
	r.dev.Log.Record(telemetry.Record{
		Uptime:        now.Sub(r.start),
		State:         r.panel.State(),
		Target:        r.panel.Selected().Target,
		Water:         r.dev.Probes.Water(),
		Sake:          r.dev.Probes.Sake(),
		WaterSetpoint: setpoint,
		Aiming:        aiming,
		Duty:          out.Duty,
		On:            out.On,
		Stop:          status.Reason,
	})
}
