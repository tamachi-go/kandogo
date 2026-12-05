package bath

import (
	"testing"
	"time"

	"github.com/tamachi-go/kandogo/internal/temperature"
)

// TestDocumentedValues 定数の doc コメントに書いた理由と結びついた値を数字で固定する
//
// ほかのテストは期待値を定数から作るので、定数を変えても通ってしまう
// 値を変えるときは定数の doc コメントも合わせて直す
func TestDocumentedValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		// safety が止める水温（docs/control.md の「安全」の 80℃）より十分手前
		{name: "water ceiling", got: int64(waterCeiling), want: int64(70 * temperature.Degree)},
		// 測れない間が空いたあとに積分が一度に跳ばないための上限
		{name: "max elapsed per update", got: int64(maxElapsedPerUpdate), want: int64(5 * time.Second)},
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
