package timeprop

import (
	"testing"
	"time"
)

const (
	testPeriod = 2 * time.Second
	// testStep On を呼ぶ間隔（testPeriod を割り切れる値にして、ON 時間をちょうどで比べられるようにする）
	testStep = 10 * time.Millisecond
)

// base テストの時刻の起点（値に意味はない）
func base() time.Time {
	return time.Date(2026, time.November, 19, 0, 0, 0, 0, time.UTC)
}

// newTestController testPeriod の Controller を出力率 duty で返す
func newTestController(t *testing.T, duty Permille) *Controller {
	t.Helper()

	c, err := New(testPeriod)
	if err != nil {
		t.Fatalf("New(%v) error = %v", testPeriod, err)
	}
	c.SetDuty(duty)
	return c
}

// onDuration start から testStep ごとに On を呼び、span の間に ON だった時間の合計を返す
func onDuration(c *Controller, start time.Time, span time.Duration) time.Duration {
	var total time.Duration
	for at := time.Duration(0); at < span; at += testStep {
		if c.On(start.Add(at)) {
			total += testStep
		}
	}
	return total
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		period  time.Duration
		wantErr bool
	}{
		{name: "negative", period: -time.Second, wantErr: true},
		{name: "zero", period: 0, wantErr: true},
		{name: "positive", period: testPeriod, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := New(tt.period)
			if (err != nil) != tt.wantErr {
				t.Fatalf("New(%v) error = %v, wantErr %v", tt.period, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if got := c.Duty(); got != Off {
				t.Errorf("New(%v).Duty() = %d, want %d", tt.period, got, Off)
			}
			if c.On(base()) {
				t.Errorf("New(%v).On() = true, want false (starts at 0%%)", tt.period)
			}
		})
	}
}

func TestSetDutyClamps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		duty Permille
		want Permille
	}{
		{name: "below zero", duty: -1, want: Off},
		{name: "zero", duty: Off, want: Off},
		{name: "in range", duty: 250, want: 250},
		{name: "full", duty: Full, want: Full},
		{name: "above full", duty: Full + 1, want: Full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, tt.duty)
			if got := c.Duty(); got != tt.want {
				t.Errorf("SetDuty(%d) then Duty() = %d, want %d", tt.duty, got, tt.want)
			}
		})
	}
}

func TestOnTimePerCycle(t *testing.T) {
	t.Parallel()

	const cycles = 3
	tests := []struct {
		name string
		duty Permille
		want time.Duration
	}{
		{name: "0% never on", duty: Off, want: 0},
		{name: "below zero never on", duty: -500, want: 0},
		{name: "0.5%", duty: 5, want: 10 * time.Millisecond},
		{name: "25%", duty: 250, want: 500 * time.Millisecond},
		{name: "50%", duty: 500, want: time.Second},
		{name: "75%", duty: 750, want: 1500 * time.Millisecond},
		{name: "100% always on", duty: Full, want: testPeriod},
		{name: "above full always on", duty: 2 * Full, want: testPeriod},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, tt.duty)
			for i := range cycles {
				start := base().Add(time.Duration(i) * testPeriod)
				if got := onDuration(c, start, testPeriod); got != tt.want {
					t.Errorf("cycle %d: on for %v, want %v", i, got, tt.want)
				}
			}
		})
	}
}

func TestOnIsAtCycleHead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		at   time.Duration
		want bool
	}{
		{name: "cycle start", at: 0, want: true},
		{name: "just before on time ends", at: 500*time.Millisecond - time.Nanosecond, want: true},
		{name: "on time ends", at: 500 * time.Millisecond, want: false},
		{name: "end of cycle", at: testPeriod - time.Nanosecond, want: false},
		{name: "next cycle start", at: testPeriod, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, 250)
			c.On(base())
			if got := c.On(base().Add(tt.at)); got != tt.want {
				t.Errorf("On(+%v) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

func TestSetDutyMidCycle(t *testing.T) {
	t.Parallel()

	// 25% の周期の途中（midCycle）で出力率を変えたときの、その周期と次の周期の ON 時間
	const midCycle = 250 * time.Millisecond
	tests := []struct {
		name          string
		to            Permille
		wantThisCycle time.Duration
		wantNextCycle time.Duration
	}{
		{
			name:          "raise waits for next cycle",
			to:            750,
			wantThisCycle: 500 * time.Millisecond,
			wantNextCycle: 1500 * time.Millisecond,
		},
		{
			name:          "lower cuts this cycle",
			to:            200,
			wantThisCycle: 400 * time.Millisecond,
			wantNextCycle: 400 * time.Millisecond,
		},
		{
			name:          "lower below elapsed stops now",
			to:            50,
			wantThisCycle: midCycle,
			wantNextCycle: 100 * time.Millisecond,
		},
		{name: "zero stops now", to: Off, wantThisCycle: midCycle, wantNextCycle: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, 250)
			got := onDuration(c, base(), midCycle)
			c.SetDuty(tt.to)
			got += onDuration(c, base().Add(midCycle), testPeriod-midCycle)
			if got != tt.wantThisCycle {
				t.Errorf("this cycle on for %v, want %v", got, tt.wantThisCycle)
			}
			if got := onDuration(c, base().Add(testPeriod), testPeriod); got != tt.wantNextCycle {
				t.Errorf("next cycle on for %v, want %v", got, tt.wantNextCycle)
			}
		})
	}
}

func TestOnTimeJumps(t *testing.T) {
	t.Parallel()

	// 50% の周期の ON の間（beforeAt）に時刻が戻ったり飛んだりしたときの、そこからの1周期と次の1周期の ON 時間
	const (
		duty     Permille = 500
		onTime            = time.Second
		beforeAt          = 100 * time.Millisecond
	)
	tests := []struct {
		name          string
		jump          time.Duration
		wantThisCycle time.Duration
		wantNextCycle time.Duration
	}{
		// 周期の始まりより後なので戻ったとは扱わず、今の周期を続ける
		{name: "back within cycle", jump: -50 * time.Millisecond, wantThisCycle: onTime, wantNextCycle: onTime},
		// 周期の始まりより前に戻ったら 1 周期まるごと OFF にし、次の周期から出力率どおりに戻る
		{name: "back before cycle start", jump: -150 * time.Millisecond, wantThisCycle: 0, wantNextCycle: onTime},
		{name: "back over a cycle", jump: -10 * testPeriod, wantThisCycle: 0, wantNextCycle: onTime},
		{name: "forward within cycle", jump: 300 * time.Millisecond, wantThisCycle: onTime, wantNextCycle: onTime},
		{name: "forward over cycles", jump: 10 * testPeriod, wantThisCycle: onTime, wantNextCycle: onTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, duty)
			c.On(base())
			if !c.On(base().Add(beforeAt)) {
				t.Fatalf("On(+%v) = false, want true before the jump", beforeAt)
			}
			jumped := base().Add(beforeAt + tt.jump)
			if got := onDuration(c, jumped, testPeriod); got != tt.wantThisCycle {
				t.Errorf("on for %v in the cycle after the jump, want %v", got, tt.wantThisCycle)
			}
			if got := onDuration(c, jumped.Add(testPeriod), testPeriod); got != tt.wantNextCycle {
				t.Errorf("on for %v in the next cycle, want %v", got, tt.wantNextCycle)
			}
		})
	}
}

func TestOnTimeKeepsGoingBack(t *testing.T) {
	t.Parallel()

	// 呼ぶたびに時刻が戻り続けても ON にならない
	tests := []struct {
		name string
		duty Permille
	}{
		{name: "25%", duty: 250},
		{name: "75%", duty: 750},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			const calls = 100
			c := newTestController(t, tt.duty)
			c.On(base())
			for i := range calls {
				now := base().Add(-time.Duration(i+1) * testStep)
				if c.On(now) {
					t.Fatalf("call %d: On(%v) = true while time keeps going back, want false", i, now)
				}
			}
		})
	}
}

func TestZeroValueNeverOn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		duty Permille
	}{
		{name: "default duty", duty: Off},
		{name: "full duty", duty: Full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c Controller
			c.SetDuty(tt.duty)
			if got := onDuration(&c, base(), testPeriod); got != 0 {
				t.Errorf("zero Controller on for %v, want 0", got)
			}
		})
	}
}

func TestCurrent(t *testing.T) {
	t.Parallel()

	// 25% で周期を始め、周期の途中（midCycle）で出力率を変えたあとの Current
	const midCycle = 250 * time.Millisecond
	tests := []struct {
		name          string
		to            Permille
		wantThisCycle Permille
		wantNextCycle Permille
	}{
		{name: "raise waits for next cycle", to: 750, wantThisCycle: 250, wantNextCycle: 750},
		{name: "lower applies now", to: 100, wantThisCycle: 100, wantNextCycle: 100},
		{name: "off applies now", to: Off, wantThisCycle: Off, wantNextCycle: Off},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, 250)
			if got := c.Current(); got != Off {
				t.Errorf("Current() before the first On = %v, want %v", got, Off)
			}
			c.On(base())
			c.SetDuty(tt.to)
			c.On(base().Add(midCycle))
			if got := c.Current(); got != tt.wantThisCycle {
				t.Errorf("Current() in this cycle = %v, want %v", got, tt.wantThisCycle)
			}
			c.On(base().Add(testPeriod))
			if got := c.Current(); got != tt.wantNextCycle {
				t.Errorf("Current() in the next cycle = %v, want %v", got, tt.wantNextCycle)
			}
		})
	}
}

func TestCurrentAfterGoingBack(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		duty Permille
	}{
		{name: "50%", duty: 500},
		{name: "full", duty: Full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestController(t, tt.duty)
			c.On(base())
			// 周期の始まりより前に戻るとその周期は OFF にするので、Current も Off にする
			c.On(base().Add(-testStep))
			if got := c.Current(); got != Off {
				t.Errorf("Current() after going back = %v, want %v", got, Off)
			}
		})
	}
}
