package skills

import (
	"fmt"
	"testing"
	"time"
)

// ============ removeTaskAt (P0 删除 Bug 回归测试) ============

func makeTasks(n int) []ScheduledMessage {
	tasks := make([]ScheduledMessage, n)
	for i := 0; i < n; i++ {
		tasks[i] = ScheduledMessage{
			ID:   fmt.Sprintf("task_%d", i+1),
			Text: fmt.Sprintf("消息 %d", i+1),
		}
	}
	return tasks
}

func TestRemoveTaskAt_RemovesMiddle(t *testing.T) {
	tasks := makeTasks(3)
	out, removed := removeTaskAt(tasks, 2)

	if removed == nil || removed.ID != "task_2" {
		t.Fatalf("期望移除 task_2, 实际: %+v", removed)
	}
	if len(out) != 2 {
		t.Fatalf("期望剩余 2 条, 实际 %d 条", len(out))
	}
	if out[0].ID != "task_1" || out[1].ID != "task_3" {
		t.Fatalf("剩余任务顺序错误: %s, %s", out[0].ID, out[1].ID)
	}
}

func TestRemoveTaskAt_RemovesFirst(t *testing.T) {
	tasks := makeTasks(3)
	out, removed := removeTaskAt(tasks, 1)

	if removed == nil || removed.ID != "task_1" {
		t.Fatalf("期望移除 task_1, 实际: %+v", removed)
	}
	if len(out) != 2 || out[0].ID != "task_2" {
		t.Fatalf("删除第一条后结果错误: %+v", out)
	}
}

func TestRemoveTaskAt_RemovesLast(t *testing.T) {
	tasks := makeTasks(3)
	out, removed := removeTaskAt(tasks, 3)

	if removed == nil || removed.ID != "task_3" {
		t.Fatalf("期望移除 task_3, 实际: %+v", removed)
	}
	if len(out) != 2 || out[1].ID != "task_2" {
		t.Fatalf("删除最后一条后结果错误: %+v", out)
	}
}

func TestRemoveTaskAt_SingleElement(t *testing.T) {
	tasks := makeTasks(1)
	out, removed := removeTaskAt(tasks, 1)

	if removed == nil || removed.ID != "task_1" {
		t.Fatalf("期望移除 task_1, 实际: %+v", removed)
	}
	if len(out) != 0 {
		t.Fatalf("期望空列表, 实际 %d 条", len(out))
	}
}

func TestRemoveTaskAt_OutOfRange(t *testing.T) {
	tasks := makeTasks(2)

	for _, idx := range []int{0, -1, 3, 100} {
		out, removed := removeTaskAt(tasks, idx)
		if removed != nil {
			t.Errorf("index=%d 越界时不应移除任何元素", idx)
		}
		if len(out) != 2 {
			t.Errorf("index=%d 越界时应返回原切片", idx)
		}
	}
}

func TestRemoveTaskAt_DoesNotMutateOriginal(t *testing.T) {
	tasks := makeTasks(3)
	_, _ = removeTaskAt(tasks, 2)

	// 原切片不应被修改（回归: 旧实现 append 原地覆盖导致数据错乱）
	if tasks[0].ID != "task_1" || tasks[1].ID != "task_2" || tasks[2].ID != "task_3" {
		t.Fatalf("原切片被意外修改: %+v", tasks)
	}
}

// ============ parseTimeArg ============

func TestParseTimeArg_Daily(t *testing.T) {
	s := &ScheduledMessages{}
	timeType, timeValue, nextRun, err := s.parseTimeArg("daily 09:00", nil)

	if err != nil {
		t.Fatalf("解析 daily 失败: %v", err)
	}
	if timeType != "daily" || timeValue != "09:00" {
		t.Fatalf("期望 daily/09:00, 实际 %s/%s", timeType, timeValue)
	}
	if nextRun <= time.Now().Unix() {
		t.Fatalf("nextRun 应在未来, 实际 %d", nextRun)
	}
}

func TestParseTimeArg_DailyInvalid(t *testing.T) {
	s := &ScheduledMessages{}
	_, _, _, err := s.parseTimeArg("daily 25:99", nil)
	if err == nil {
		t.Fatal("非法时间 25:99 应报错")
	}
}

func TestParseTimeArg_Weekly(t *testing.T) {
	s := &ScheduledMessages{}
	timeType, timeValue, nextRun, err := s.parseTimeArg("weekly 1 10:00", nil)

	if err != nil {
		t.Fatalf("解析 weekly 失败: %v", err)
	}
	if timeType != "weekly" || timeValue != "1 10:00" {
		t.Fatalf("期望 weekly/1 10:00, 实际 %s/%s", timeType, timeValue)
	}
	if nextRun <= time.Now().Unix() {
		t.Fatalf("nextRun 应在未来")
	}
	// 验证下次运行确实是周一
	loc, _ := time.LoadLocation("Asia/Shanghai")
	next := time.Unix(nextRun, 0).In(loc)
	if next.Weekday() != time.Monday {
		t.Fatalf("期望周一, 实际 %s", next.Weekday())
	}
}

func TestParseTimeArg_WeeklyInvalidDay(t *testing.T) {
	s := &ScheduledMessages{}
	_, _, _, err := s.parseTimeArg("weekly 7 10:00", nil)
	if err == nil {
		t.Fatal("星期 7 越界应报错 (合法范围 0-6)")
	}
}

func TestParseTimeArg_OnceAbsolute(t *testing.T) {
	s := &ScheduledMessages{}
	future := time.Now().AddDate(0, 0, 30).Format("2006-01-02") + " 12:00"
	timeType, _, nextRun, err := s.parseTimeArg(future, nil)

	if err != nil {
		t.Fatalf("解析绝对时间失败: %v", err)
	}
	if timeType != "once" {
		t.Fatalf("期望 once, 实际 %s", timeType)
	}
	if nextRun <= time.Now().Unix() {
		t.Fatalf("nextRun 应在未来")
	}
}

func TestParseTimeArg_OncePast(t *testing.T) {
	s := &ScheduledMessages{}
	_, _, _, err := s.parseTimeArg("2020-01-01 12:00", nil)
	if err == nil {
		t.Fatal("过去的时间应报错")
	}
}

func TestParseTimeArg_HHMM(t *testing.T) {
	s := &ScheduledMessages{}
	timeType, _, nextRun, err := s.parseTimeArg("23:59", nil)

	if err != nil {
		t.Fatalf("解析 HH:MM 失败: %v", err)
	}
	if timeType != "once" {
		t.Fatalf("期望 once, 实际 %s", timeType)
	}
	if nextRun <= time.Now().Unix() {
		t.Fatalf("HH:MM 已过则应为明天, nextRun 应在未来")
	}
}

func TestParseTimeArg_Garbage(t *testing.T) {
	s := &ScheduledMessages{}
	for _, arg := range []string{"abc", "", "99:99", "daily", "weekly"} {
		if _, _, _, err := s.parseTimeArg(arg, nil); err == nil {
			t.Errorf("非法输入 %q 应报错", arg)
		}
	}
}

// ============ calcNextRun ============

func TestCalcNextRun_Daily(t *testing.T) {
	s := &ScheduledMessages{}
	next := s.calcNextRun("daily", "08:30", nil)

	if next <= time.Now().Unix() {
		t.Fatalf("daily 下次运行应在未来, 实际 %d", next)
	}
	// 不超过 24 小时后
	if next > time.Now().Add(25*time.Hour).Unix() {
		t.Fatalf("daily 下次运行不应超过 24 小时后")
	}
}

func TestCalcNextRun_Weekly(t *testing.T) {
	s := &ScheduledMessages{}
	next := s.calcNextRun("weekly", "0 09:00", nil)

	if next <= time.Now().Unix() {
		t.Fatalf("weekly 下次运行应在未来")
	}
	// 不超过 7 天后
	if next > time.Now().AddDate(0, 0, 8).Unix() {
		t.Fatalf("weekly 下次运行不应超过 7 天后")
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	if time.Unix(next, 0).In(loc).Weekday() != time.Sunday {
		t.Fatalf("weekly 0 应为周日")
	}
}

func TestCalcNextRun_Invalid(t *testing.T) {
	s := &ScheduledMessages{}
	cases := []struct{ timeType, timeValue string }{
		{"daily", "bad"},
		{"weekly", "bad"},
		{"weekly", "9 10:00"},
		{"once", "12:00"}, // once 不应有下次
		{"unknown", "x"},
	}
	for _, c := range cases {
		if got := s.calcNextRun(c.timeType, c.timeValue, nil); got != 0 {
			t.Errorf("calcNextRun(%s, %s) 应返回 0, 实际 %d", c.timeType, c.timeValue, got)
		}
	}
}

// ============ getTimezone ============

func TestGetTimezone_Default(t *testing.T) {
	s := &ScheduledMessages{}
	loc := s.getTimezone(nil)
	if loc == nil {
		t.Fatal("默认时区不应为 nil")
	}
}

func TestGetTimezone_Invalid(t *testing.T) {
	s := &ScheduledMessages{}
	loc := s.getTimezone(map[string]interface{}{"timezone": "Not/AZone"})
	if loc == nil {
		t.Fatal("非法时区应回退默认值而非 nil")
	}
}
