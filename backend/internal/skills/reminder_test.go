package skills

import (
	"testing"
	"time"
)

// ============ parseReminderTime ============

func TestParseReminderTime_RelativeMinutes(t *testing.T) {
	s := &Reminder{}
	got, err := s.parseReminderTime("30m")
	if err != nil {
		t.Fatalf("解析 30m 失败: %v", err)
	}
	want := time.Now().Add(30 * time.Minute).Unix()
	if diff := got - want; diff < -2 || diff > 2 {
		t.Fatalf("30m 期望约 %d, 实际 %d", want, got)
	}
}

func TestParseReminderTime_RelativeHours(t *testing.T) {
	s := &Reminder{}
	got, err := s.parseReminderTime("2h")
	if err != nil {
		t.Fatalf("解析 2h 失败: %v", err)
	}
	want := time.Now().Add(2 * time.Hour).Unix()
	if diff := got - want; diff < -2 || diff > 2 {
		t.Fatalf("2h 期望约 %d, 实际 %d", want, got)
	}
}

func TestParseReminderTime_RelativeDays(t *testing.T) {
	s := &Reminder{}
	got, err := s.parseReminderTime("1d")
	if err != nil {
		t.Fatalf("解析 1d 失败: %v", err)
	}
	want := time.Now().AddDate(0, 0, 1).Unix()
	if diff := got - want; diff < -2 || diff > 2 {
		t.Fatalf("1d 期望约 %d, 实际 %d", want, got)
	}
}

func TestParseReminderTime_AbsoluteHHMM(t *testing.T) {
	s := &Reminder{}
	got, err := s.parseReminderTime("23:59")
	if err != nil {
		t.Fatalf("解析 23:59 失败: %v", err)
	}
	if got <= time.Now().Unix() {
		t.Fatalf("HH:MM 应解析为未来时间（已过则明天）")
	}
}

func TestParseReminderTime_Invalid(t *testing.T) {
	s := &Reminder{}
	for _, arg := range []string{"abc", "", "0m", "-5m", "99:99", "m", "1x"} {
		if _, err := s.parseReminderTime(arg); err == nil {
			t.Errorf("非法输入 %q 应报错", arg)
		}
	}
}

// ============ formatDuration ============

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{-time.Minute, "已到期"},
		{30 * time.Minute, "30分钟后"},
		{2 * time.Hour, "2小时后"},
		{48 * time.Hour, "2天后"},
	}
	for _, c := range cases {
		if got := formatDuration(c.d); got != c.want {
			t.Errorf("formatDuration(%v) = %q, 期望 %q", c.d, got, c.want)
		}
	}
}
