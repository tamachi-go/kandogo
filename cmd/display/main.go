// Display SSD1306 OLED にタイトルとダミーの温度を出し、約1秒ごとに値を変える
//
// OLED が見つからない（I2C エラー）ときはシリアルにエラーを出して再試行する
package main

import (
	"image/color"
	"machine"
	"math"
	"time"

	"tinygo.org/x/drivers/ssd1306"
	"tinygo.org/x/tinyfont"
	"tinygo.org/x/tinyfont/proggy"

	"github.com/tamachi-go/kandogo/internal/sweep"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

const (
	// sdaPin ボード定義の I2C1_SDA_PIN（GP6）と同じ
	sdaPin = machine.D4
	// sclPin ボード定義の I2C1_SCL_PIN（GP7）と同じ
	sclPin       = machine.D5
	i2cFrequency = 400 * machine.KHz
	// displayAddress モジュールの I2C アドレス（ドライバの既定は 0x3D なので明示する）
	displayAddress = 0x3C
	displayWidth   = 128
	displayHeight  = 64

	updateInterval = time.Second
	retryInterval  = 2 * time.Second
	// haltReportInterval 止まったあとに設定の誤りを出し直す間隔
	haltReportInterval = 2 * time.Second

	// textLeft などの座標はピクセル単位で、y は文字のベースライン
	textLeft      = 0
	titleBaseline = 10
	sakeBaseline  = 30
	waterBaseline = 42

	// sakeLow / sakeHigh / sakeStep ダミーの酒温を sakeLow から sakeHigh まで sakeStep ずつ上げて戻す
	sakeLow  = 30 * temperature.Degree
	sakeHigh = 55 * temperature.Degree
	sakeStep = temperature.Degree / 2
	// waterOffset ダミーの水温を酒温よりどれだけ高くするか
	waterOffset = 15 * temperature.Degree
)

func main() {
	bus := machine.I2C1
	// 失敗するのはピンや周波数の指定が不正なときだけで、再試行しても直らない
	if err := bus.Configure(machine.I2CConfig{Frequency: i2cFrequency, SDA: sdaPin, SCL: sclPin}); err != nil {
		halt(err)
	}

	display := ssd1306.NewI2C(bus)
	sake := sweep.Range{Low: sakeLow, High: sakeHigh, Step: sakeStep}
	ready := false
	for tick := int32(0); ; tick++ {
		start := time.Now()
		// Configure は I2C のエラーを返さないので、Display の結果で接続を判断する
		if !ready {
			display.Configure(ssd1306.Config{Width: displayWidth, Height: displayHeight, Address: displayAddress})
		}
		draw(display, sake.At(tick))
		if err := display.Display(); err != nil {
			println("display:", err.Error())
			ready = false
			time.Sleep(retryInterval)
			continue
		}
		ready = true
		time.Sleep(updateInterval - time.Since(start))
	}
}

func draw(display *ssd1306.Device, sakeTemp temperature.MilliCelsius) {
	font := &proggy.TinySZ8pt7b
	// SSD1306 は単色なので、透明扱いの黒以外なら点灯する
	white := color.RGBA{R: math.MaxUint8, G: math.MaxUint8, B: math.MaxUint8, A: math.MaxUint8}
	display.ClearBuffer()
	tinyfont.WriteLine(display, font, textLeft, titleBaseline, "kandogo", white)
	tinyfont.WriteLine(display, font, textLeft, sakeBaseline, "sake  "+sakeTemp.String()+"C", white)
	tinyfont.WriteLine(display, font, textLeft, waterBaseline, "water "+(sakeTemp+waterOffset).String()+"C", white)
}

// halt シリアルモニタを後から開いても見えるよう、設定の誤りを出し続けて止まる
func halt(err error) {
	for {
		println("i2c config error (fix sdaPin / sclPin / i2cFrequency in the code, not the wiring):", err.Error())
		time.Sleep(haltReportInterval)
	}
}
