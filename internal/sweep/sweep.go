// Package sweep 表示や制御の確認用のダミー値として、下限と上限の間を一定の刻みで往復する温度を作る
package sweep

import "github.com/tamachi-go/kandogo/internal/temperature"

// legs 1周期は上りと下りの2区間
const legs = 2

// Range 往復する範囲と1ティックあたりの刻み
//
// Step が 0 以下、または High が Low 以下のときは常に Low を返す
type Range struct {
	Low  temperature.MilliCelsius
	High temperature.MilliCelsius
	Step temperature.MilliCelsius
}

// At tick 回目の値を返す
//
// Low から Step ずつ上がり、High を超えない最後の値で折り返して Low まで戻る（三角波）
// tick が溢れて負になっても周期内の値を返す
func (r Range) At(tick int32) temperature.MilliCelsius {
	if r.Step <= 0 || r.High <= r.Low {
		return r.Low
	}
	steps := int32((r.High - r.Low) / r.Step)
	if steps == 0 {
		return r.Low
	}
	period := legs * steps
	k := (tick%period + period) % period
	if k > steps {
		k = period - k
	}
	return r.Low + temperature.MilliCelsius(k)*r.Step
}
