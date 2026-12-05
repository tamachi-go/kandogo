package thermometer

import "testing"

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
		// 互換品（Family A3）が変換中ビットを正しく返さない約 1ms を、ReadBit 1 回 約 71µs で 2 倍以上覆う
		{name: "convert start polls", got: int64(convertStartPolls), want: 30},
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
