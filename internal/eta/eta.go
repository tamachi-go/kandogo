// Package eta 加熱中の酒温の上がり方から、目標に届くまでの残り時間を見積もる
//
// 直近 window の酒温と水温を sampleInterval ごとに記録し、最小二乗で今の酒温の上がり方を求める
// 酒温が上がるほど周りへ逃げる熱が増えて上がり方が鈍るので、上がり方が酒温に比例して lossTimeConstant の速さで落ちるとみて、
// 「目標 − 今の酒温」だけ上がる時間を求める（そのまま割ると、冷えた状態からの飛びきり燗では 10 分以上短く出る）
// 目標の近くでは水温の目標が下がってさらに鈍るので、求めた時間を slowdownPercent 倍して長めに見せる
// 上がり方が落ち着いていないとき（始めた直後・湯の熱だけで酒が温まっている間など）は、外れた見込みを出さないよう見積もらない
// 温度は呼び出し側が渡すので、machine に依存せずホストでテストできる
package eta

import (
	"math"
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

const (
	// sampleInterval 温度を記録する間隔（見積もりもこの間隔でだけ更新し、表示が毎秒ばたつかないようにする）
	sampleInterval = 30 * time.Second
	// window 上がり方を求める期間
	//
	// DS18B20 の分解能（1/16℃）に対して、ふだんの上がり方（0.3〜0.5℃/分）で 1.5〜2.5℃ 動く長さ
	window = 5 * time.Minute
	// maxSamples window に入る記録の数（両端を含む）
	maxSamples = int(window/sampleInterval) + 1
	// minSpan 見積もるのに要る記録の期間
	//
	// 始めてすぐ（酒温がまだ動かない数分）に、小さな上がり方で長すぎる見込みを出さないため
	minSpan = 4 * time.Minute
	// minRiseMilliPerMinute 上がり方（m℃/分）がこれより小さければ見積もらない
	minRiseMilliPerMinute = 50
	// lossTimeConstant 酒温が上がるにつれて上がり方が落ちる時定数
	//
	// 全開で温めているとき、上がり方 r は酒温 S に対して r = (S∞ − S) / lossTimeConstant のように落ちるとみる
	// （S∞ はヒーターの熱と周りへ逃げる熱が釣り合う温度。酒温が 1℃ 上がると上がり方は 1/lossTimeConstant ℃/分 落ちる）
	// 実測（heat-test18、20℃ から 55℃）では酒温の上がり方が 25℃ で約 0.62℃/分、53℃ で約 0.30℃/分で、1℃ あたり約 0.011℃/分落ちた（約 90 分）
	// internal/bath の熱モデル（nominal）の熱容量 ÷ 逃げる熱でも約 100 分
	lossTimeConstant = 90 * time.Minute
	// slowdownPercent 上がり方の落ち方を見込んで求めた時間に、さらに掛ける割合（%）
	//
	// 目標の近くで水温の目標が下がって上がり方が鈍る分（実測とシミュレーションのログ再生で 100〜115% を比べて選んだ）
	slowdownPercent = 105
	// accelPercent 後半の上がり方が全体の上がり方のこの割合（%）を超えたら、まだ速くなっている途中として見積もらない
	//
	// 加熱を始めた直後は酒温の上がり方が数分かけて速くなるので、そのまま割ると見込みが何十分も長く出る
	accelPercent = 120
	// decelPercent 後半の上がり方が全体の上がり方のこの割合（%）以下なら、鈍っている途中として見積もらない
	//
	// 湯の熱で速く上がったあとや、止めている間に上がらなかったあとは、全体の上がり方で割ると見込みが短く出る
	decelPercent = 80
	// waterFollowPercent 水温の上がり方が酒温の上がり方のこの割合（%）以下なら見積もらない
	//
	// ヒーターで温め続けているときは湯と酒がほぼ同じ速さで上がる（実測で水温は酒温の 0.85〜1 倍）
	// 給湯器のお湯から始めた直後のように、湯に溜まった熱で酒だけが速く上がっている間は、その速さが続かないため
	waterFollowPercent = 50
	percent            = 100
	// staleAfter 最後の記録からこれだけたったら、見積もりを古いとして使わない
	//
	// 止めていたあと加熱し直した直後（まだ Add していない）や、酒温が読めない間に前の見込みを出し続けないため
	staleAfter = 2 * sampleInterval
	// maxLeft これより長い見込みは出さない（表示を 2 桁に収める）
	//
	// 加熱時間の上限（safety の maxHeatingTime）は見ないので、~95 MIN と出たまま上限で止まりうる
	maxLeft = 99 * time.Minute
	// riseHysteresis 見込みが前に出した値よりこれだけ以上増えるまでは、前の値を出し続ける
	//
	// 当てはめの小さな揺れで 43 → 44 → 43 分のように行き来しないため（減るほうはすぐ出す）
	riseHysteresis = 2 * time.Minute
	// minStreak 見積もれた回がこれだけ続くまでは見込みを出さない（sampleInterval ごとなので約 2 分）
	//
	// 出始めは上がり方がまだ速くなっている途中で r を小さく見積もり、ln がそれを大きくするため
	// （実測の飛びきり燗で、出始めの見込みが実際より 20 分ほど長く出て、30 秒ごとに数分ずつ急に減った）
	minStreak = 5
)

// sample 記録した酒温と水温 1 組
type sample struct {
	at          time.Time
	sake, water temperature.MilliCelsius
}

func sakeOf(s sample) temperature.MilliCelsius  { return s.sake }
func waterOf(s sample) temperature.MilliCelsius { return s.water }

// Estimator 加熱中の酒温と水温を受け取り、目標に届くまでの残り時間を見積もる
//
// ゼロ値は何も記録していない状態で、そのまま使える
// 加熱を止めている間は Add を呼ばない（止めていた間の記録は window を過ぎると捨てる）
// 目標が変わったら記録を消して見積もり直す
// 排他しないので goroutine 間で共有しない
type Estimator struct {
	target  temperature.MilliCelsius
	samples [maxSamples]sample
	// count samples の先頭から使っている数（古い順）
	count int
	// left / known 出している見込みと、見込みを出しているか
	left  time.Duration
	known bool
	// streak 見積もれた回が続いている数（見積もれなかった回・記録が古くなったときに 0 に戻す）
	streak int
}

// Reset 記録と見積もりを消す
func (e *Estimator) Reset() {
	*e = Estimator{}
}

// Add 加熱中に測った時刻 now の酒温 sake と水温 water を、目標 target とともに渡す
//
// sake と water には検証済みの値だけ渡す
// 前の記録から sampleInterval たっていなければ何もしない
func (e *Estimator) Add(now time.Time, target, sake, water temperature.MilliCelsius) {
	if target != e.target {
		e.Reset()
		e.target = target
	}
	if e.count > 0 {
		since := now.Sub(e.samples[e.count-1].at)
		switch {
		case since < 0:
			// 時刻が戻ったら記録が当てにならないので最初からやり直す
			e.Reset()
			e.target = target
		case since < sampleInterval:
			return
		case since > staleAfter:
			// Left が古いとして -- を出していた見込みは、戻ったときに使わず、続いた数も数え直す
			e.known = false
			e.streak = 0
		}
	}
	e.push(sample{at: now, sake: sake, water: water})
	left, known := e.estimate()
	e.left, e.known = settle(e.left, e.known, left, e.confirm(known))
}

// settle 出している見込み shown（shownKnown なら出している）と新しい見込み next から、次に出す見込みを返す
//
// 増えるほうは riseHysteresis 以上増えたときだけ変え、減るほうはすぐ変える（-- から戻ったときは next をそのまま出す）
func settle(shown time.Duration, shownKnown bool, next time.Duration, nextKnown bool) (time.Duration, bool) {
	if !nextKnown {
		return 0, false
	}
	if shownKnown && next > shown && next-shown < riseHysteresis {
		return shown, true
	}
	return next, true
}

// Left 時刻 now の時点で、見積もった残り時間を分単位に切り上げて返す
//
// 見積もれないとき（記録が足りない・上がり方が小さい・上がり方が落ち着いていない・maxLeft より長い・最後の記録が古い・時刻が最後の記録より前に戻った・見積もれた回が minStreak 続いていない）は false を返す
// 記録を消すのは次の Add に任せ、ここでは読むだけにする
func (e *Estimator) Left(now time.Time) (time.Duration, bool) {
	if !e.known {
		return 0, false
	}
	if since := now.Sub(e.samples[e.count-1].at); since < 0 || since > staleAfter {
		return 0, false
	}
	return e.left, true
}

// confirm このたび見積もれたか known を数え、見積もれた回が minStreak 続いたかを返す（見積もれなかったら数え直す）
func (e *Estimator) confirm(known bool) bool {
	if !known {
		e.streak = 0
		return false
	}
	e.streak++
	return e.streak >= minStreak
}

// push s を記録し、window より古い記録を捨てる（いっぱいなら最も古い記録を捨てる）
func (e *Estimator) push(s sample) {
	if e.count == maxSamples {
		copy(e.samples[:], e.samples[1:])
		e.count--
	}
	e.samples[e.count] = s
	e.count++
	stale := 0
	for stale < e.count && s.at.Sub(e.samples[stale].at) > window {
		stale++
	}
	copy(e.samples[:], e.samples[stale:e.count])
	e.count -= stale
}

// estimate 今の記録から残り時間を見積もる
func (e *Estimator) estimate() (time.Duration, bool) {
	recorded := e.samples[:e.count]
	if e.count < 2 || recorded[e.count-1].at.Sub(recorded[0].at) < minSpan {
		return 0, false
	}
	all := fit(recorded, sakeOf)
	if !all.risingAtLeast(minRiseMilliPerMinute) || !e.steady(all) {
		return 0, false
	}
	gap := max(e.target-recorded[e.count-1].sake, 0)
	rise, ok := all.timeToRise(gap)
	if !ok {
		return 0, false
	}
	left := ceilMinute(rise * slowdownPercent / percent)
	if left > maxLeft {
		return 0, false
	}
	return left, true
}

// steady 酒温の上がり方 all がこの先も続きそうか返す（速くなっている・鈍っている途中や、湯の熱だけで上がっているときは false）
func (e *Estimator) steady(all slope) bool {
	recorded := e.samples[:e.count]
	newer := fit(recorded[e.count/2:], sakeOf)
	if newer.fasterThan(all, accelPercent) || !newer.fasterThan(all, decelPercent) {
		return false
	}
	return fit(recorded, waterOf).fasterThan(all, waterFollowPercent)
}

// ceilMinute d を分単位に切り上げる（届く直前でも 0 分とは出さないよう、1 分より短ければ 1 分にする）
func ceilMinute(d time.Duration) time.Duration {
	rounded := d.Truncate(time.Minute)
	if rounded < d {
		rounded += time.Minute
	}
	return max(rounded, time.Minute)
}

// slope 最小二乗で求めた上がり方（rise / span、m℃/秒）
//
// 割り算の誤差を避けるため、分子と分母のまま持つ
type slope struct {
	// rise m℃・秒、span 秒²（span は 2 点以上の時刻が違えば正）
	rise, span int64
}

// fit samples の value（酒温か水温）を時刻の一次式に当てはめた傾きを返す
func fit(samples []sample, value func(sample) temperature.MilliCelsius) slope {
	n := int64(len(samples))
	var sumT, sumS, sumTT, sumTS int64
	for _, s := range samples {
		// 桁あふれしないよう、先頭からの差で計算する
		t := int64(s.at.Sub(samples[0].at) / time.Second)
		d := int64(value(s) - value(samples[0]))
		sumT += t
		sumS += d
		sumTT += t * t
		sumTS += t * d
	}
	return slope{rise: n*sumTS - sumT*sumS, span: n*sumTT - sumT*sumT}
}

// risingAtLeast 上がり方が milliPerMinute（m℃/分）以上か返す
func (s slope) risingAtLeast(milliPerMinute int64) bool {
	secondsPerMinute := int64(time.Minute / time.Second)
	return s.span > 0 && s.rise*secondsPerMinute >= milliPerMinute*s.span
}

// fasterThan 上がり方が other の pct %より大きいか返す（どちらの span も正であること）
func (s slope) fasterThan(other slope, pct int64) bool {
	return s.span > 0 && s.rise*other.span*percent > other.rise*s.span*pct
}

// timeToRise 今の上がり方 s から、上がり方が lossTimeConstant で落ちるとみて gap だけ上がるのにかかる時間を返す（s は正であること）
//
// r = (S∞ − S) / τ を解くと、gap だけ上がる時間は −τ × ln(1 − gap / (r × τ))
// gap が r × τ（この上がり方のまま釣り合う温度までの差）以上なら届かないので false を返す
// 浮動小数を避ける方針（FPU がない）の例外で、表示用かつ 30 秒に 1 回なので許す
func (s slope) timeToRise(gap temperature.MilliCelsius) (time.Duration, bool) {
	// headroom 今の酒温から釣り合う温度までの差（m℃）
	headroom := float64(s.rise) / float64(s.span) * lossTimeConstant.Seconds()
	if float64(gap) >= headroom {
		return 0, false
	}
	return time.Duration(-math.Log1p(-float64(gap)/headroom) * float64(lossTimeConstant)), true
}
