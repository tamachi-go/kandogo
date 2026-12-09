package safety

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// fastRisePerMinute 水温がこの上昇率（℃/分）以上なら空焚き・湯が少なすぎるとみなす
	//
	// 実測ではフル出力で正常でも 1℃/分未満（室温付近で約 0.68℃/分）なので、1℃/分の 3 倍を大幅に速いとする
	fastRisePerMinute = 3 * temperature.Degree
	// riseWindowSpan 上昇率を見る窓の長さ
	//
	// DS18B20 の分解能（0.0625℃）に対して 3℃ の差が十分大きく、空焚きを長く続けない長さ
	riseWindowSpan = time.Minute
	// riseMinSpan 窓が埋まる前でも、サンプルの幅がこれ以上あれば上昇率を比べる
	//
	// 空焚きを窓が埋まるまで待たずに早く止めるため（3℃/分なら 1.5℃ の差で、分解能に対して十分大きい）
	riseMinSpan = 30 * time.Second
	// riseSampleInterval 上昇率を見るために水温を残す間隔
	riseSampleInterval = 10 * time.Second
	// riseSamples 窓の両端を含むサンプルの数
	riseSamples = int(riseWindowSpan/riseSampleInterval) + 1

	// stallMinDuty この出力率以上で加熱しているときだけ「上がらない」を判定する
	//
	// 実測から、出力率 d・水温 T（℃）での水温の上昇率は約 0.68×d − 0.0103×(T − 21) ℃/分
	// 0.0103 はフル出力の実測 2 点（21℃ 付近 約 0.68℃/分・50℃ 付近 約 0.38℃/分）の傾き (0.68 − 0.38) / (50 − 21)
	// 80% 程度では 65℃ 付近で 10 分に 1℃ を下回るので、熱燗・飛びきり燗（酒が室温 20℃ のうちは水温の目標が 67.7〜70℃）で誤って止めうる
	// 実機でも目標の近くで出力が 819‰ 前後に留まることがあった
	// 95% なら水温の目標の上限（70℃）でも約 0.14℃/分（10 分で約 1.4℃）と stallMinRise を上回るので、ほぼ全開のときに限る
	// 冷えた湯から加熱する間は水温が目標よりずっと低く出力が Full に張り付くので、断線はそこで見つけられる
	stallMinDuty timeprop.Permille = 950
	// stallWindow stallMinDuty 以上の出力をこの時間続けたら、水温が上がったか確かめる
	//
	// stallMinDuty の上昇率の近似では、水温の目標の上限（70℃）で 5 分では約 0.71℃ しか上がらず stallMinRise に届かないので、10 分にする
	// 空焚き（3℃/分）・水温の上限・加熱時間の上限は別にあるので、断線に気づくのが遅れても危なくない
	stallWindow = 10 * time.Minute
	// stallMinRise stallWindow の間に水温がこれ未満しか上がらなければ断線・接触不良とみなす
	//
	// 実測からの近似では一番上がりにくい stallMinDuty・水温 70℃ でも 10 分で約 1.4℃ 上がり、ヒーターが断線・剥がれていればほぼ 0℃ なので、その間にとる
	stallMinRise = 1 * temperature.Degree
	// stallResetAfter 出力が stallMinDuty を下回ったままこの時間続いたら追跡をやめる
	//
	// 出力率が stallMinDuty 前後で揺れるたびに測り直して、いつまでも判定しないことがないよう、短く下回る間は一時停止にとどめる
	stallResetAfter = time.Minute
)

const secondsPerMinute = int64(time.Minute / time.Second)

// sample ある時点の水温
type sample struct {
	// at Monitor の戻らない経過時間
	at   time.Duration
	temp temperature.MilliCelsius
}

// riseWindow 直近 riseWindowSpan の水温を riseSampleInterval ごとに残す固定長のリングバッファ
//
// アロケーションせず、浮動小数も使わずに上昇率を出すため
// ゼロ値は空の窓
type riseWindow struct {
	samples [riseSamples]sample
	// next 次に書き込む位置
	next  int
	count int
}

// add 時刻 at の水温 temp を、前のサンプルから riseSampleInterval 経っていれば残す
func (w *riseWindow) add(at time.Duration, temp temperature.MilliCelsius) {
	if w.count > 0 && at-w.newest().at < riseSampleInterval {
		return
	}
	w.samples[w.next] = sample{at: at, temp: temp}
	w.next = (w.next + 1) % riseSamples
	w.count = min(w.count+1, riseSamples)
}

// newest 最後に残したサンプル（count が 0 のときは使わない）
func (w *riseWindow) newest() sample {
	return w.samples[(w.next+riseSamples-1)%riseSamples]
}

// oldest 残っているうちで一番古いサンプル（count が 0 のときは使わない）
func (w *riseWindow) oldest() sample {
	return w.samples[(w.next+riseSamples-w.count)%riseSamples]
}

// tooFast 一番古いサンプルと最後のサンプルの幅が riseMinSpan 以上あり、その間の上昇率が fastRisePerMinute 以上か
//
// 読めない時間があってサンプルの間が空いたときも、実際の経過時間で割る（窓の長さで割って厳しくしすぎない）
func (w *riseWindow) tooFast() bool {
	if w.count == 0 {
		return false
	}
	oldest := w.oldest()
	newest := w.newest()
	span := newest.at - oldest.at
	if span < riseMinSpan {
		return false
	}
	rise := int64(newest.temp) - int64(oldest.temp)
	seconds := int64(span / time.Second)
	// rise / seconds >= fastRisePerMinute / 60 を、割り算せず溢れない範囲の掛け算で比べる
	return rise*secondsPerMinute >= int64(fastRisePerMinute)*seconds
}

// stallCheck 高い出力で加熱を続けた間に水温が上がったかの追跡
//
// ゼロ値は追跡していない状態
type stallCheck struct {
	active bool
	// base 追跡を始めた（直前に確かめた）ときの水温
	base temperature.MilliCelsius
	// pushed base を取ってから stallMinDuty 以上の出力を続けた時間の合計
	pushed time.Duration
	// paused 出力が stallMinDuty を続けて下回っている時間
	paused time.Duration
}

// update elapsed だけ時間が進んだことを取り込み、上がらないと判定したら true を返す
//
// heating が false（保温中）になったら追跡をやめる
// 出力 duty が stallMinDuty を下回る間は一時停止し、stallResetAfter 続いたら追跡をやめる
// stallWindow ごとに確かめ、上がっていれば今の水温から次の窓を始める（途中で断線しても気づくため）
func (s *stallCheck) update(elapsed time.Duration, heating bool, duty timeprop.Permille, water probe) bool {
	if !heating || !water.hasTemp {
		*s = stallCheck{}
		return false
	}
	if duty < stallMinDuty {
		if !s.active {
			return false
		}
		s.paused += elapsed
		if s.paused >= stallResetAfter {
			*s = stallCheck{}
		}
		return false
	}
	if !s.active {
		*s = stallCheck{active: true, base: water.temp}
		return false
	}
	s.paused = 0
	s.pushed += elapsed
	if s.pushed < stallWindow {
		return false
	}
	if int64(water.temp)-int64(s.base) < int64(stallMinRise) {
		return true
	}
	*s = stallCheck{active: true, base: water.temp}
	return false
}
