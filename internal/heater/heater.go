// Package heater 安全判定と操作画面の状態から、ヒーターのゲートを今 ON にするかを決める
//
// 出力率は internal/bath で決め、internal/timeprop の時間比例で ON/OFF にする
// ゲートを ON にするのは「運転中（加熱中・保温中）」かつ「safety が ON にしてよいと判定した」かつ「時間比例で ON の時間」のときだけ
// 実際のピンは呼び出し側が動かすので、machine に依存せずホストでテストできる
//
// 設計上の限界:
//   - 止めて再開するたびに（長押しの中止も含み、確かめを挟まないので何度でもできる）safety は Idle で上昇率・上がらない判定・加熱時間を消す
//     そのため空焚きでも上昇率で止めるまで最短 30 秒（safety の riseMinSpan）は加熱でき、加熱時間の上限も再開で数え直す
//     最後の砦は温度ヒューズ（99℃）
//   - Update を毎ループ呼ばなくなると（パニックやメインループの停止）ゲートは最後の状態のまま残る
//     cmd/kandogo が動かすウォッチドッグ（board.WatchdogTimeout の 3 秒）でチップごとリセットされ、ゲートは OFF から始まる
package heater

import (
	"fmt"
	"time"

	"github.com/tamachi-go/kandogo/internal/bath"
	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

// Input Update に渡す、その時点の状況
type Input struct {
	Now time.Time
	// Running 操作画面が加熱中か保温中か（ui.Heating / ui.Holding）
	Running bool
	// Status 同じループで safety.Monitor.Update が返した判定
	Status safety.Status
	// Measured 同じループで温度を測り終えたか（bath はこのときだけ進める）
	Measured bool
	// Target 目標の酒温
	Target temperature.MilliCelsius
}

// Output Update の結果
type Output struct {
	// On ゲートを High（ヒーター ON）にするか
	On bool
	// Duty 実際にゲートを動かしている出力率（次のループで safety.Input.Duty に渡す）
	//
	// ゲートを止めているときは timeprop.Off
	Duty timeprop.Permille
}

// Driver 出力率を決めてゲートの ON/OFF に変える
//
// 運転を始めるとき・止めたあとに再開するときに bath を Resume か Reset する
// （bath は返した出力率がそのままヒーターに出る前提で積分するため、止めている間は進めない）
// 手動で止めたときと、safety が理由を付けずに ON を許さなかったとき（一時的に読めないなど）は Resume し、
// 同じ目標で短く止めただけなら bath は積分を残して続きから制御する
// safety が理由を付けて止めたあとは Reset する（異常の間に溜めた積分は、湯と酒の状況を表しているとは限らないため）
// 排他しないので goroutine 間で共有しない
type Driver struct {
	bath bath.Controller
	prop *timeprop.Controller
	// driving 前回の Update でゲートを動かしていた（false から true になったら bath を Resume か Reset する）
	driving bool
	// faulted 最後にゲートを動かしてから、safety が理由を付けて止めた（再開するときに bath を Reset する）
	faulted bool
}

// New 時間比例の周期 period の Driver を返す
//
// period が 0 以下ならエラーを返す
func New(period time.Duration) (*Driver, error) {
	prop, err := timeprop.New(period)
	if err != nil {
		return nil, fmt.Errorf("heater: %w", err)
	}
	return &Driver{prop: prop}, nil
}

// Update in から今ゲートを ON にするかと、そのときの出力率を返す
//
// メインループで毎回呼び、返した On をそのままゲートに出す（周期より十分短い間隔で呼ぶこと）
func (d *Driver) Update(in Input) Output {
	if !in.Running || !in.Status.HeatAllowed || in.Status.Reason != safety.None {
		d.driving = false
		// 確かめて再開する前に理由が消えても、再開するまで覚えておく
		d.faulted = d.faulted || in.Status.Reason != safety.None
		// 再開したとき、測るまでの間に前の出力率で ON にしないよう落としておく
		d.prop.SetDuty(timeprop.Off)
		return Output{Duty: timeprop.Off}
	}
	if !d.driving {
		d.driving = true
		d.restartBath()
	}
	if in.Measured {
		d.prop.SetDuty(d.bath.Update(bath.Input{
			Now:    in.Now,
			Target: in.Target,
			Water:  in.Status.Water,
			Sake:   in.Status.Sake,
		}))
	}
	on := d.prop.On(in.Now)
	return Output{On: on, Duty: d.prop.Current()}
}

// WaterSetpoint bath が今狙っている水温の目標を返す（制御の調整のための記録用）
//
// 前回の Update でゲートを動かしていなかったときと、bath が水温の目標を決めずに Off にしているときは false を返す
func (d *Driver) WaterSetpoint() (temperature.MilliCelsius, bool) {
	if !d.driving {
		return 0, false
	}
	return d.bath.WaterSetpoint()
}

// restartBath 止めていた bath を再開する（safety が理由を付けて止めたあとなら最初から制御し直す）
func (d *Driver) restartBath() {
	if d.faulted {
		d.bath.Reset()
	} else {
		d.bath.Resume()
	}
	d.faulted = false
}
