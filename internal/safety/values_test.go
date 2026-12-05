package safety

import (
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

// TestDocumentedValues docs と定数の doc コメントに書いた安全の値を数字で固定する
//
// ほかのテストは期待値を定数から作るので、定数を変えても通ってしまう
// 値を変えるときは docs/control.md と定数の doc コメントも合わせて直す
func TestDocumentedValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		// docs/control.md の「安全」の水温の上限（例 80℃）
		{name: "water limit", got: int64(waterLimit), want: int64(80 * temperature.Degree)},
		// docs/control.md の「安全」の最大加熱時間（数値は定数の doc コメント）
		{name: "max heating time", got: int64(maxHeatingTime), want: int64(90 * time.Minute)},
		// docs/control.md の「安全」の保温時間の上限（2時間・30分ずつ・合計3時間・残り5分）
		{name: "max holding time", got: int64(maxHoldingTime), want: int64(2 * time.Hour)},
		{name: "holding extension", got: int64(holdingExtension), want: int64(30 * time.Minute)},
		{name: "max holding total", got: int64(maxHoldingTotal), want: int64(3 * time.Hour)},
		{name: "holding warn before", got: int64(holdingWarnBefore), want: int64(5 * time.Minute)},
		// docs/control.md の「安全」のセンサーが読めない・値が異常（数値は定数の doc コメント）
		{name: "sensor timeout", got: int64(sensorTimeout), want: int64(5 * time.Second)},
		{name: "max step", got: int64(maxStep), want: int64(5 * temperature.Degree)},
		{name: "max consecutive failures", got: int64(maxConsecutiveFailures), want: 3},
		// docs/control.md の「制御方針」の空焚き（3℃/分以上）
		{name: "fast rise per minute", got: int64(fastRisePerMinute), want: int64(3 * temperature.Degree)},
		// docs/control.md の「安全」の限界（空焚きでも最短30秒は加熱できる）
		{name: "rise min span", got: int64(riseMinSpan), want: int64(30 * time.Second)},
		// docs/control.md の「制御方針」の上がらない（ほぼ全開で10分に1℃未満）
		{name: "stall min duty", got: int64(stallMinDuty), want: 950},
		{name: "stall window", got: int64(stallWindow), want: int64(10 * time.Minute)},
		{name: "stall min rise", got: int64(stallMinRise), want: int64(1 * temperature.Degree)},
		// 出力が揺れるときに追跡をやめるまでの時間（数値は定数の doc コメント）
		{name: "stall reset after", got: int64(stallResetAfter), want: int64(time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.got != tt.want {
				t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
			}
		})
	}
}
