// Package blink TinyGo の GOROOT にしかない machine を使う、run のテスト用のパッケージ
package blink

import "machine"

// LED ボードの LED のピン
func LED() machine.Pin {
	return machine.LED
}
