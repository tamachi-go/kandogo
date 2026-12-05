// Package thermometer 1-Wire バス上の DS18B20 を探し、温度を変換させて読む
package thermometer

import (
	"errors"
	"fmt"
	"time"

	"github.com/tamachi-go/kandogo/internal/romcode"
	"github.com/tamachi-go/kandogo/internal/scratchpad"
	"github.com/tamachi-go/kandogo/internal/temperature"
)

// ConversionTime 12 ビット分解能（工場出荷時の設定）での温度変換の最大時間
const ConversionTime = 750 * time.Millisecond

// convertStartPolls Convert T の直後に変換中ビットを読む回数の上限
//
// 互換品（Family A3、https://github.com/cpetrich/counterfeit_DS18B20）は変換を始めてから約 1ms、変換中ビットを正しく返さない
// onewire の ReadBit は 1 回で少なくとも約 71µs（3µs + 8µs + 60µs の待ち）なので、30 回で約 2ms 待つ
const convertStartPolls = 30

// 1-Wire / DS18B20 のコマンド（データシートの値）
//
// tinygo.org/x/drivers/ds18b20 には Read Power Supply がなく、
// tinygo.org/x/drivers/onewire は machine に依存してホストでテストできないので、ここにまとめて持つ
const (
	// searchROM バス上のデバイスの ROM コードを探す
	searchROM = 0xF0
	// convertT 温度変換を始めさせる
	convertT = 0x44
	// readScratchpad スクラッチパッドを読む
	readScratchpad = 0xBE
	// readPowerSupply 寄生電源のデバイスがあると、続くビットが 0 に読める
	readPowerSupply = 0xB4
)

// ErrParasitePower Read Power Supply の応答が 0 だった
//
// 寄生電源で動く DS18B20 がある（VDD が 3.3V につながっていない）か、
// データ線が Low のまま（GND に触れているなど）のどちらか
// onewire の Reset は Low をプレゼンスとみなすので、Low 張り付きでもここに来る
var ErrParasitePower = errors.New("parasite-powered DS18B20 or bus stuck low (check VDD to 3V3 and DQ)")

// ErrNotConverting Convert T を送った直後の読み取りスロットが、上限の回数まで 1 だった
//
// 変換を始めた DS18B20 が 1 つもない（命令が届かなかった）ので、スクラッチパッドには前回の値が残っている
// 前回の値は CRC も正しいので、Read では気づけない
var ErrNotConverting = errors.New("no DS18B20 started converting after Convert T")

// Bus 1-Wire バス（tinygo.org/x/drivers/onewire の Device が満たす）
type Bus interface {
	// Select バスをリセットして rom のデバイスを選ぶ（rom が空なら全デバイス）
	Select(rom []byte) error
	// Write b を LSB から 1 バイト送る
	Write(b byte)
	// Read LSB から 1 バイト受け取る（誰も応答しなければプルアップで 0xFF）
	Read() byte
	// ReadBit 1 ビット受け取り 0 か 1 を返す
	ReadBit() byte
}

// Searcher 1-Wire バス上のデバイスの ROM コードを探す（tinygo.org/x/drivers/onewire の Device が満たす）
type Searcher interface {
	// Search cmd（Search ROM など）で探し、見つかったデバイスの ROM コードを返す
	Search(cmd byte) ([][]byte, error)
}

// Discover バス上の DS18B20 を探し、known にないものを足して返す
//
// 一部の ROM コードが不正でも、正しく読めたものは足して返す
func Discover(s Searcher, known []romcode.Code) ([]romcode.Code, error) {
	found, err := s.Search(searchROM)
	if err != nil {
		return known, fmt.Errorf("search: %w", err)
	}
	var errs []error
	for _, b := range found {
		c, err := romcode.ParseDS18B20(b)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		known = romcode.AppendNew(known, c)
	}
	return known, errors.Join(errs...)
}

// CheckPower バス上の全 DS18B20 が VDD から給電されているか確かめる
//
// 寄生電源の DS18B20 は変換中に強いプルアップが要り、この回路では変換中にバスが Low に張り付く
// データ線が Low のままのときも ErrParasitePower になる
func CheckPower(bus Bus) error {
	if err := bus.Select(nil); err != nil {
		return fmt.Errorf("select all: %w", err)
	}
	bus.Write(readPowerSupply)
	if bus.ReadBit() == 0 {
		return ErrParasitePower
	}
	return nil
}

// ConvertAll バス上の全 DS18B20 に温度変換を始めさせ、始まったことを確かめる
//
// 変換には最大 ConversionTime かかる
// CheckPower で全 DS18B20 が VDD から給電されていると確かめてから呼ぶ前提
// VDD から給電された DS18B20 は変換中の読み取りスロットに 0 を返すので、直後に 0 を一度も読めなければ変換が始まっていない
// 寄生電源では変換中に強いプルアップが要って読み取りスロットを出せないので、この確かめ方は使えない
// 読み取りスロットはバス上で AND になるので、一部の DS18B20 だけが始めなかったときは見分けられない
func ConvertAll(bus Bus) error {
	if err := bus.Select(nil); err != nil {
		return fmt.Errorf("select all: %w", err)
	}
	bus.Write(convertT)
	for range convertStartPolls {
		if bus.ReadBit() == 0 {
			return nil
		}
	}
	return ErrNotConverting
}

// Read rom の DS18B20 から変換済みの温度を読む
func Read(bus Bus, rom romcode.Code) (temperature.MilliCelsius, error) {
	if err := bus.Select(rom[:]); err != nil {
		return 0, fmt.Errorf("select: %w", err)
	}
	bus.Write(readScratchpad)
	var sp [scratchpad.Size]byte
	for i := range sp {
		sp[i] = bus.Read()
	}
	t, err := scratchpad.Decode(sp[:])
	if err != nil {
		return 0, fmt.Errorf("scratchpad % X: %w", sp, err)
	}
	return t, nil
}
