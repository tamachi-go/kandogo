package main

import (
	"image/color"
	"machine"
	"math"
	"time"

	"tinygo.org/x/drivers/ssd1306"
	"tinygo.org/x/tinyfont"
	"tinygo.org/x/tinyfont/proggy"

	"github.com/tamachi-go/kandogo/internal/screen"
)

const (
	i2cFrequency = 400 * machine.KHz
	// displayAddress モジュールの I2C アドレス（ドライバの既定は 0x3D なので明示する）
	displayAddress = 0x3C
	displayWidth   = 128
	displayHeight  = 64

	// renderInterval 画面を組み立て直す間隔
	//
	// 組み立てで文字列をアロケーションするので、毎ループではなくこの間隔にする
	renderInterval = 50 * time.Millisecond
	// refreshInterval 内容が変わらなくても OLED に送り直す間隔（経過時間の秒を進め、OLED の再起動からも戻す）
	//
	// 1 フレームの転送でメインループが約 25ms 止まり、その間ボタンを読めないので頻繁には送らない
	refreshInterval = 250 * time.Millisecond
	// retryInterval OLED が見つからなかったときに設定し直すまでの間隔
	retryInterval = 2 * time.Second

	// textLeft などの座標はピクセル単位で、y は文字のベースライン
	textLeft = 0
	// charAdvance 1 文字ごとに x を進める幅
	//
	// フォントの XAdvance（6）のままだと字間が 1 ピクセルしかなく詰まって見えるので、1 ピクセル広げる
	// screen.Columns はこの幅で 128 ピクセルに収まる文字数にしている
	charAdvance = 7
	// firstBaseline 1 行目のベースライン（フォントのベースラインより上の高さ）
	firstBaseline = 7
	// lineHeight 行の間隔（フォントの YAdvance）
	lineHeight = 10
)

// display SSD1306 OLED に screen.Lines を出す
//
// 内容が変わったときと refreshInterval ごとにだけ送り、I2C のエラーが出たら retryInterval 後に設定し直す
type display struct {
	device *ssd1306.Device
	ready  bool
	shown  screen.Lines
	// renderedAt 最後に Due が true を返した時刻
	renderedAt time.Time
	// sentAt 最後に OLED へ送った（または送ろうとして失敗した）時刻
	sentAt time.Time
}

// newDisplay bus を I2C1 として設定し、OLED の display を返す
//
// OLED が見つからなくても止まらず、Show のたびに設定し直す
func newDisplay(bus *machine.I2C, sda, scl machine.Pin) *display {
	if err := bus.Configure(machine.I2CConfig{Frequency: i2cFrequency, SDA: sda, SCL: scl}); err != nil {
		halt("i2c", err)
	}
	return &display{device: ssd1306.NewI2C(bus)}
}

// Due 時刻 now に画面を組み立て直すかを返す（true を返したら Show を呼ぶ）
func (d *display) Due(now time.Time) bool {
	if now.Sub(d.renderedAt) < renderInterval {
		return false
	}
	d.renderedAt = now
	return true
}

// Show 時刻 now に lines を出す（前回と同じで refreshInterval 経っていなければ送らない）
func (d *display) Show(now time.Time, lines screen.Lines) {
	elapsed := now.Sub(d.sentAt)
	if !d.ready && elapsed < retryInterval {
		return
	}
	if d.ready && lines == d.shown && elapsed < refreshInterval {
		return
	}
	d.sentAt = now
	// Configure は I2C のエラーを返さないので、Display の結果で接続を判断する
	if !d.ready {
		d.device.Configure(ssd1306.Config{Width: displayWidth, Height: displayHeight, Address: displayAddress})
	}
	d.draw(lines)
	if err := d.device.Display(); err != nil {
		println("display:", err.Error())
		d.ready = false
		return
	}
	d.ready = true
	d.shown = lines
}

func (d *display) draw(lines screen.Lines) {
	font := &proggy.TinySZ8pt7b
	// SSD1306 は単色なので、透明扱いの黒以外なら点灯する
	white := color.RGBA{R: math.MaxUint8, G: math.MaxUint8, B: math.MaxUint8, A: math.MaxUint8}
	d.device.ClearBuffer()
	for row, line := range lines {
		y := int16(firstBaseline + row*lineHeight)
		x := int16(textLeft)
		// WriteLine はフォントの XAdvance で進めるので、1 文字ずつ charAdvance で描く
		for _, c := range line {
			tinyfont.DrawChar(d.device, font, x, y, c, white)
			x += charAdvance
		}
	}
}
