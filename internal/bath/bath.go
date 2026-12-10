// Package bath 湯煎で酒温を目標に合わせるためのヒーターの出力率を決める
//
// ヒーターは水マスの外側にあり、酒には湯を介してしか熱が届かないので、カスケード制御にする
//   - 外側: 酒温の目標と今の酒温から水温の目標を決める（酒が冷たいうちは高め、近づくにつれて目標＋少しに下げる）
//     比例だけだと、酒から逃げる熱が想定より多いときに酒温が目標の手前で止まるので、目標の近くでだけ遅い積分（trim）で水温の目標を足す
//   - 内側: 水温を水温の目標へ PI 制御で追い、出力率を出す
//
// 湯は酒より熱容量が大きく、目標より熱い湯に溜めた熱はヒーターを切っても酒に流れ込み続ける
// そのため水温の目標の上乗せは「湯の余分な熱が酒の足りない熱を超えない」範囲に抑え、オーバーシュートを防ぐ
// 定数の多くは docs/control.md の熱量の目安（約 38W・湯約 700ml・酒 180ml・フル出力で水温が室温付近で約 0.68℃/分、50℃ 付近で約 0.38℃/分）から決めた
// 実測に当てはめた熱モデルのシミュレーションと実機の加熱・保温で確かめた
// 水温の目標の上乗せ（holdMargin）は、実機の保温で要った湯と酒の差（日向燗 30℃ で約 0.7℃、熱燗 50℃ で約 2℃）に合わせた
//
// 安全との役割分担: ヒーターを止める判定（センサー異常・水温の上限・空焚き・時間の上限）は internal/safety が行う
// ここで Off にするのは安全側に倒すためだけで、読めない温度のときと、酒温が目標＋ sakeCutoff 以上のとき
// 後者は保温中に水温プローブが湯から外れて低く読め、出力が Full に張り付くのを酒温の側で止めるため
// （保温中は safety の「上がらない」判定が効かず、safety は水温と酒温の矛盾を見ていないため）
//
// 浮動小数は使わない（RP2040 に FPU がないため）
package bath

import (
	"time"

	"github.com/tamachi-go/kandogo/internal/safety"
	"github.com/tamachi-go/kandogo/internal/temperature"
	"github.com/tamachi-go/kandogo/internal/timeprop"
)

const (
	// waterCeiling 水温の目標の上限
	//
	// safety が止める水温（80℃）より十分手前にして、制御が上限で止まらないようにする
	waterCeiling = 70 * temperature.Degree
	// waterFloor 水温の目標の下限
	//
	// これより低い目標は出力が Off になるだけなので、極端な読み取りで桁があふれないよう頭打ちにする
	waterFloor = 0 * temperature.Degree
	// holdMarginBase / holdMarginReference / holdMarginSlopeNum / holdMarginSlopeDen 酒温が目標ちょうどのときの水温の目標の、
	// 酒温の目標からの上乗せ（holdMargin）を決める定数
	//
	// 保温中は酒タンポの口から逃げる熱を湯から補う必要があり、湯と酒の温度差がその分要る
	// 逃げる熱は酒と周囲の温度差に比例し、実測では要る差が約 0.07℃ ×（酒温 − 室温）（日向燗 30℃ で約 0.7℃、熱燗 50℃ で約 2℃）
	// 上乗せをその差より少し大きくし（holdMarginBase）、余った分で酒温は目標の少し上に落ち着く（ui が到達と判定できるよう少し上を狙う）
	// 上乗せが要る差に近いと、比例だけで酒温が落ち着く位置が目標ちょうどになり、最後の 1℃ がなかなか上がらない
	// 室温は測れないので、ふつうの室温 holdMarginReference を使う（5℃ ずれると酒温が落ち着く位置は約 0.25℃ ずれる）
	// 加熱を始めたときの水温・酒温は、給湯器のお湯や冷蔵庫の酒から始めると室温と大きく違うので使わない
	// シミュレーション（実測に当てはめた熱モデル）では到達から 30 分後の酒温が目標の +0.3〜+0.4℃
	holdMarginBase      = 600 * temperature.MilliCelsius(1)
	holdMarginReference = 20 * temperature.Degree
	holdMarginSlopeNum  = 7
	holdMarginSlopeDen  = 100
	// reheatAllowance 保温で落ち着く水温（目標＋ holdMargin）から、加熱を始めるときに湯が熱すぎるとみなすまでの余裕
	//
	// 保温中の水温は trim や時間比例の揺れで目標＋ holdMargin より上下するので、保温のあと同じ目標で加熱し直しても知らせないだけの幅をとる
	// シミュレーションでは保温で落ち着く水温が目標＋ holdMargin の −0.1〜+0.1℃（当てはめどおり）、
	// 酒の損失が 1.5 倍だと目標が高いほど trim が効いて +0.2℃（日向燗）〜 +1.4℃（飛びきり燗、保温 2 時間で境の約 0.1℃ 下）
	// 酒の損失が約 1.6 倍以上（飛びきり燗、熱燗は約 1.7 倍以上）だと、保温のあとの再加熱で知らせることがある（知らせるだけで加熱は続く）
	// この余裕の湯の余分な熱が酒に移ると、酒温は保温の位置（目標の +0.2〜+0.4℃）から湯と酒の熱容量の比の分（約 1.2℃）ほど上がる
	// 酒の損失が少なく室温が高い湯煎では境ちょうどの湯からのオーバーシュートが許容（1.5℃）を少し超えうる（約 1.6℃）が、
	// sakeCutoff（目標＋3℃）には届かない
	reheatAllowance = 1500 * temperature.MilliCelsius(1)
	// sakeLeadNum / sakeLeadDen 酒温が目標に足りない 1℃ あたりに水温の目標へ上乗せする量（℃ / ℃）
	//
	// 損失なしで湯と酒が一気に混ざるとみなすと、湯の余分な熱（湯の熱容量 × 上乗せ）が酒の足りない熱（酒の熱容量 × 足りない温度）を超えるとオーバーシュートする
	// その見方では、湯約 700ml＋水マス（約 3000 J/K）と酒 180ml＋酒タンポ（約 800 J/K）の比は約 0.27 で、1/2 はそれより大きい
	// シミュレーション（TestSimulatePresets・TestSimulateRobustness）では、酒が目標から遠いうちは、湯は上乗せ込みの目標まで上がらない（水温の最高は約 62℃）
	// 係数を小さくするとかえってオーバーシュートが増える
	// オーバーシュートの最大は、1/2 で約 1.4℃、1/4 で約 1.7℃（許容の maxOvershoot 1.5℃ を超える）
	// 1 でもテストは通りオーバーシュートの最大は約 1.0℃ だが、届くのが 1/2 より遅くなる（平均で約 2 分、最大で約 12 分）ので 1 にはしない
	// 3/2 以上では加熱時間の上限（90 分）を超える組み合わせが出る
	sakeLeadNum = 1
	sakeLeadDen = 2
	// sakeCutoff 酒温が目標＋これ以上なら、水温によらず Off にする
	//
	// 正常なら酒温は目標の +1.5℃ 以内に収まるので、それより十分上にする
	sakeCutoff = 3 * temperature.Degree

	// trimAim trim が狙う酒温の、目標からの上乗せ
	//
	// 比例だけで酒温が目標に届かないときに、目標ちょうどではなく少し上に落ち着かせ、ui が到達と判定できるようにする
	trimAim = temperature.Degree / 4
	// trimBand 酒温が目標＋ trimAim からこれ以内のときだけ trim を進める
	//
	// 加熱の途中（酒がまだ冷たい間）に積分が溜まると、到達のときに湯が熱すぎてオーバーシュートするため
	// 比例だけで酒温が止まる位置は (holdMargin − 損失で要る湯と酒の差) / (1 + sakeLead) だけ目標からずれ、
	// 酒の損失と伝熱の比が実測の約 2.5 倍でもこの幅に入る（狭めるとオーバーシュートは減るが、届かない損失の幅が狭まる）
	trimBand = 3 * temperature.Degree
	// trimLimit trim で水温の目標に足す量の上限
	//
	// 酒の損失と伝熱の比が実測の約 2.5 倍（目標 55℃ で湯と酒の差が約 7℃ 要る）でも補える量
	trimLimit = 5 * temperature.Degree
	// trimDegreesPerDegreeMinuteNum / trimDegreesPerDegreeMinuteDen 酒温が狙いに 1℃ 足りない状態が 1 分続いたときに水温の目標へ足す量（℃ / (℃・分)）
	//
	// 酒温が水温を追う時定数（約 3〜4 分）より十分遅くし、到達の前後で振動しないようにする（積分時間は約 16 分）
	trimDegreesPerDegreeMinuteNum = 1
	trimDegreesPerDegreeMinuteDen = 16

	// proportionalPermillePerDegree 水温が目標に 1℃ 足りないときの比例分の出力率（‰ / ℃）
	//
	// 2.5℃ 足りなければフル出力にする
	// 湯はフル出力でも 1℃/分未満（実測で室温付近 約 0.68℃/分）でしか上がらない（遅れが小さい）ので、強めにしても振動しにくい
	proportionalPermillePerDegree = 400
	// integralPermillePerDegreeMinute 水温が目標に 1℃ 足りない状態が 1 分続いたときに積分分に足す出力率（‰ / (℃・分)）
	//
	// 保温中は湯と酒の損失を補う出力が要り、比例だけでは水温が目標より下に残るので、その差を積分で埋める
	// 実測に当てはめた熱モデル（室温 20℃）では日向燗 30℃ で約 1.5 割・飛びきり燗 55℃ で約 5 割が要り、比例だけで残る差は約 0.4〜1.3℃
	// 実測の飛びきり燗の保温（室温約 22℃）は平均約 5〜6 割で、比例だけなら約 1.4℃ 残る
	// 積分時間は約 5 分（proportionalPermillePerDegree / この値）で、湯の温まり方（数分）より遅くして振動を避ける
	integralPermillePerDegreeMinute = 80
	// millisPerMinute 1 分のミリ秒（積分の和の時間の単位）
	millisPerMinute = int64(time.Minute / time.Millisecond)
	// integralUnit 積分の和の単位（MilliCelsius × ミリ秒）から ℃・分に直す割る数
	integralUnit = int64(temperature.Degree) * millisPerMinute
	// maxElapsedPerUpdate 1 回の Update で積分に数える経過時間の上限
	//
	// 呼び出しが 1 秒ごとなので、測れない間が空いたあとなどに積分が一度に跳ばないようにする
	maxElapsedPerUpdate = 5 * time.Second
	// resumeWithin Resume のあと、止めていた時間がこれ以内なら積分（内側の積分と trim）を残して続きから制御する
	//
	// 積分は湯と酒から逃げる熱を補う分を覚えていて、目標の近くで消すと覚え直すまで（積分時間 5〜16 分）酒温が目標の手前で止まる
	// （実測: 熱燗の目標の 0.8℃ 手前で止めて 18 秒後に再開すると、届くまで約 14 分かかった）
	// 長く止めると湯も酒も冷めて、覚えた分が今の状況に合わなくなるので、ui の操作で止めて少し考え直す程度の時間にする
	resumeWithin = 5 * time.Minute
)

// Input Update に渡す、その時点の状況
type Input struct {
	Now time.Time
	// Target 目標の酒温（preset.Preset.Target）
	Target temperature.MilliCelsius
	// Water / Sake safety.Status の水温・酒温（読めなかった値と跳んだ値を除いたもの）
	Water safety.Reading
	Sake  safety.Reading
}

// Controller 水温と酒温から、酒温を目標に合わせるヒーターの出力率を決める
//
// 加熱を始めるとき（目標を変えたとき、止めたあとに再開するときも）に Resume を呼ぶ
// 異常で止めたあとなど、溜めた積分を信用できないときは Reset を呼ぶ
// 積分の windup 対策は「返した出力率がそのままヒーターに出る」前提なので、safety.Status.HeatAllowed が false の間は
// Update を呼ばず、再開するときに Resume（または Reset）する
// 止めている間に Update を呼んで結果を捨てた場合、出していない熱のぶん積分が溜まっているので、Resume ではなく Reset する
// 加熱中も保温中も同じ式で動き、酒温が目標に近づくと水温の目標が下がって自然に保温に移る
// ゼロ値ですぐ使える
// 排他しないので goroutine 間で共有しない
type Controller struct {
	// integral 水温の目標との差の積分（MilliCelsius × ミリ秒、出力率が 0〜Full に収まる範囲に頭打ち）
	integral int64
	// trim 酒温の狙いとの差の積分（MilliCelsius × ミリ秒、水温の目標に足す量が 0〜trimLimit に収まる範囲に頭打ち）
	trim int64
	// lastNow 最後に温度を使えた Update の時刻（started が false なら使わない）
	lastNow time.Time
	started bool
	// setpoint 最後の Update で狙った水温の目標（aiming が false なら使わない）
	setpoint temperature.MilliCelsius
	aiming   bool
	// learnedTarget integral と trim を溜めたときの目標の酒温
	learnedTarget temperature.MilliCelsius
	// resuming Resume のあと、まだ温度を使えた Update をしていない（止めていた時間を lastNow から測る）
	resuming bool
}

// Update in の温度から、次の周期の出力率を返す
//
// 温度を測った回（1 秒ごと）に呼ぶ想定
// 水温か酒温が読めないときは Off を返し、積分は進めない
// 酒温が目標＋ sakeCutoff 以上のときも Off を返す
func (c *Controller) Update(in Input) timeprop.Permille {
	c.aiming = false
	if !in.Water.Valid || !in.Sake.Valid {
		return timeprop.Off
	}
	c.forgetIfStale(in)
	elapsed := c.advance(in.Now)
	if int64(in.Sake.Temp) >= int64(in.Target)+int64(sakeCutoff) {
		return timeprop.Off
	}
	waterTarget := c.waterTarget(in.Target, in.Sake.Temp)
	c.setpoint, c.aiming = waterTarget, true
	duty := c.heat(waterTarget, in.Water.Temp, elapsed)
	// フル出力のときと水温の目標が上限のときは、水温の目標を上げても効かないので trim を増やさない
	c.addTrim(in.Target, in.Sake.Temp, elapsed, duty == timeprop.Full || waterTarget >= waterCeiling)
	return duty
}

// WaterSetpoint 最後の Update で狙った水温の目標を返す
//
// その Update が水温の目標を決めずに Off を返したとき（読めない温度・酒温が目標＋ sakeCutoff 以上）と、
// Reset・Resume のあとまだ Update していないときは false を返す
func (c *Controller) WaterSetpoint() (temperature.MilliCelsius, bool) {
	return c.setpoint, c.aiming
}

// Reset 積分と時刻を消し、最初から制御し直す
func (c *Controller) Reset() {
	*c = Controller{}
}

// Resume 止めていた制御を再開する
//
// 時刻だけ消し、積分は次に温度を使える Update で決める
// 目標が同じで、止めていた時間（最後に温度を使えた Update から）が resumeWithin 以内なら積分を残して続きから制御し、
// そうでなければ Reset と同じく最初から制御し直す
func (c *Controller) Resume() {
	c.started = false
	c.aiming = false
	c.resuming = true
}

// forgetIfStale 積分が in の状況に合わなくなっていれば消す（目標を変えたとき・Resume のあと長く止めていたとき）
func (c *Controller) forgetIfStale(in Input) {
	pause := in.Now.Sub(c.lastNow)
	// 時刻が戻ったときは止めていた時間がわからないので、長く止めていたものとみなす
	longPause := c.resuming && (pause < 0 || pause > resumeWithin)
	if in.Target != c.learnedTarget || longPause {
		c.integral, c.trim = 0, 0
	}
	c.learnedTarget = in.Target
	c.resuming = false
}

// advance 前回温度を使えた Update から now までに進んだ時間を返す（初回と戻ったときは 0、maxElapsedPerUpdate で頭打ち）
func (c *Controller) advance(now time.Time) time.Duration {
	var elapsed time.Duration
	if c.started {
		elapsed = min(max(now.Sub(c.lastNow), 0), maxElapsedPerUpdate)
	}
	c.started = true
	c.lastNow = now
	return elapsed
}

// heat 水温 water を waterTarget に近づける出力率を返し、elapsed だけ積分を進める（内側の PI）
func (c *Controller) heat(waterTarget, water temperature.MilliCelsius, elapsed time.Duration) timeprop.Permille {
	diff := int64(waterTarget) - int64(water)
	proportional := diff * proportionalPermillePerDegree / int64(temperature.Degree)
	unclamped := proportional + c.integralPermille()
	// 出力が張り付いている向きへは積分を進めない（windup を防ぐ）
	saturatedHigh := unclamped >= int64(timeprop.Full) && diff > 0
	saturatedLow := unclamped <= int64(timeprop.Off) && diff < 0
	if !saturatedHigh && !saturatedLow {
		c.integral = min(max(c.integral+diff*elapsed.Milliseconds(), 0), maxIntegral())
	}
	return timeprop.Permille(min(max(proportional+c.integralPermille(), int64(timeprop.Off)), int64(timeprop.Full)))
}

// addTrim 酒温 sake が目標 target の近くなら、狙い（target + trimAim）との差を elapsed だけ trim に積む
//
// 狙いより上なら減らし、0 より下にはしない（想定より損失が少ないときは比例分だけで目標の少し上に落ち着く）
// stuck が true（水温の目標を上げても効かない）なら、増やす向きにだけ進めない（windup を防ぐ）
func (c *Controller) addTrim(target, sake temperature.MilliCelsius, elapsed time.Duration, stuck bool) {
	diff := int64(target) + int64(trimAim) - int64(sake)
	if diff > int64(trimBand) || (diff > 0 && stuck) {
		return
	}
	c.trim = min(max(c.trim+diff*elapsed.Milliseconds(), 0), maxTrim())
}

func (c *Controller) integralPermille() int64 {
	return c.integral * integralPermillePerDegreeMinute / integralUnit
}

// trimBoost trim で水温の目標に足す量（MilliCelsius）
func (c *Controller) trimBoost() int64 {
	return c.trim * trimDegreesPerDegreeMinuteNum / (trimDegreesPerDegreeMinuteDen * millisPerMinute)
}

// waterTarget 目標の酒温 target と今の酒温 sake、trim から水温の目標を返す
//
// 酒温が目標ちょうどなら target + holdMargin(target) + trim、足りない 1℃ ごとに sakeLeadNum / sakeLeadDen ℃ 高くし、waterCeiling を超えない
func (c *Controller) waterTarget(target, sake temperature.MilliCelsius) temperature.MilliCelsius {
	lead := (int64(target) - int64(sake)) * sakeLeadNum / sakeLeadDen
	wt := int64(target) + int64(holdMargin(target)) + lead + c.trimBoost()
	return temperature.MilliCelsius(min(max(wt, int64(waterFloor)), int64(waterCeiling)))
}

// holdMargin 酒温が目標 target ちょうどのときの、水温の目標の target からの上乗せ
//
// holdMarginBase に、target が holdMarginReference を超える 1℃ ごとに holdMarginSlopeNum / holdMarginSlopeDen ℃ を足す
// （日向燗 30℃ で 1.3℃、熱燗 50℃ で 2.7℃、飛びきり燗 55℃ で 3.05℃）
func holdMargin(target temperature.MilliCelsius) temperature.MilliCelsius {
	above := max(target-holdMarginReference, 0)
	return holdMarginBase + above*holdMarginSlopeNum/holdMarginSlopeDen
}

// WarmWaterLimit 目標の酒温 target で加熱を始めるときに、湯が熱すぎるとみなす水温の境（これより高ければ熱すぎる）
//
// 保温で落ち着く水温（target + holdMargin(target)）に reheatAllowance を足した値
// これより熱い湯の余分な熱はヒーターを切っても酒に流れ込み、酒温が目標を大きく超え得る
func WarmWaterLimit(target temperature.MilliCelsius) temperature.MilliCelsius {
	return target + holdMargin(target) + reheatAllowance
}

// maxIntegral 積分分がちょうど Full になる積分の和（これより大きくしない）
func maxIntegral() int64 {
	return int64(timeprop.Full) * integralUnit / integralPermillePerDegreeMinute
}

// maxTrim 水温の目標に足す量がちょうど trimLimit になる trim（これより大きくしない）
func maxTrim() int64 {
	return int64(trimLimit) * trimDegreesPerDegreeMinuteDen * millisPerMinute / trimDegreesPerDegreeMinuteNum
}
