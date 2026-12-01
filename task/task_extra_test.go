package task_test

import (
	"learning-go/task"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestValidateDueDate(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"   ", "", false},
		{"2026-12-01", "2026-12-01", false},
		{" 2026-12-01 ", "2026-12-01", false},
		{"2026-02-30", "", true}, // 存在しない日付
		{"2026/12/01", "", true},
		{"12-01", "", true},
		{"tomorrow", "", true},
	}

	for _, tt := range tests {
		got, err := task.ValidateDueDate(tt.in)
		if (err != nil) != tt.wantErr {
			t.Errorf("ValidateDueDate(%q): err=%v, wantErr=%v", tt.in, err, tt.wantErr)
			continue
		}
		if got != tt.want {
			t.Errorf("ValidateDueDate(%q): got=%q, want=%q", tt.in, got, tt.want)
		}
	}
}

func TestOverdue(t *testing.T) {
	today := time.Date(2026, 11, 27, 15, 30, 0, 0, time.Local)

	tests := []struct {
		name string
		task task.Task
		want bool
	}{
		{"昨日が期限", task.Task{Status: task.StatusTodo, DueDate: "2026-11-26"}, true},
		{"今日が期限（期限切れではない）", task.Task{Status: task.StatusTodo, DueDate: "2026-11-27"}, false},
		{"明日が期限", task.Task{Status: task.StatusTodo, DueDate: "2026-11-28"}, false},
		{"完了済みは対象外", task.Task{Status: task.StatusCompleted, DueDate: "2026-11-01"}, false},
		{"処理済は期限切れになりうる", task.Task{Status: task.StatusProcessed, DueDate: "2026-11-01"}, true},
		{"期限なし", task.Task{Status: task.StatusTodo}, false},
		{"不正な日付は無視", task.Task{Status: task.StatusTodo, DueDate: "abc"}, false},
	}

	for _, tt := range tests {
		if got := tt.task.Overdue(today); got != tt.want {
			t.Errorf("%s: got=%v, want=%v", tt.name, got, tt.want)
		}
	}
}

func TestNextID(t *testing.T) {
	if got := task.NextID(nil); got != 1 {
		t.Errorf("空のとき: got=%d, want=1", got)
	}

	tasks := []task.Task{{ID: 10}, {ID: 33}, {ID: 7}}
	if got := task.NextID(tasks); got != 34 {
		t.Errorf("got=%d, want=34", got)
	}
}

func TestNormalize(t *testing.T) {
	tasks := []task.Task{
		{ID: 1, Title: "ok", Status: task.StatusCompleted, Priority: task.PriorityHigh},
		{ID: 2, Title: "bad status", Status: "???", Priority: task.PriorityLow},
		{ID: 3, Title: "bad priority", Status: task.StatusTodo, Priority: ""},
		{ID: 1, Title: "dup id", Status: task.StatusTodo, Priority: task.PriorityLow},
		{ID: 0, Title: "zero id", Status: task.StatusTodo, Priority: task.PriorityLow},
	}

	got := task.Normalize(tasks)

	if got[0].Status != task.StatusCompleted || got[0].Priority != task.PriorityHigh {
		t.Errorf("正常なタスクが変更されています: %+v", got[0])
	}
	if got[1].Status != task.StatusTodo {
		t.Errorf("未知のステータスが未着手になっていません: %+v", got[1])
	}
	if got[2].Priority != task.PriorityMedium {
		t.Errorf("未知の重要度が中になっていません: %+v", got[2])
	}

	seen := map[int]bool{}
	for _, tk := range got {
		if tk.ID <= 0 || seen[tk.ID] {
			t.Errorf("IDが一意な正の値になっていません: %+v", got)
		}
		seen[tk.ID] = true
	}
	if got[0].ID != 1 {
		t.Errorf("最初に出現したIDは維持されるべきです: got=%d", got[0].ID)
	}
}

func TestNormalizeNegativePomodoros(t *testing.T) {
	tasks := []task.Task{
		{ID: 1, Status: task.StatusTodo, Priority: task.PriorityLow, Pomodoros: -5},
		{ID: 2, Status: task.StatusTodo, Priority: task.PriorityLow, Pomodoros: 3},
	}

	got := task.Normalize(tasks)

	if got[0].Pomodoros != 0 || got[1].Pomodoros != 3 {
		t.Errorf("負の回数は 0 に、正の回数はそのまま: %+v", got)
	}
}

// ---- 期限までの日数・緊急度 ----

func TestDaysLeft(t *testing.T) {
	today := time.Date(2026, 11, 28, 23, 59, 0, 0, time.Local) // 時刻は影響しない

	tests := []struct {
		name   string
		task   task.Task
		want   int
		wantOK bool
	}{
		{"今日", task.Task{DueDate: "2026-11-28"}, 0, true},
		{"明日", task.Task{DueDate: "2026-11-29"}, 1, true},
		{"2日後（月をまたぐ）", task.Task{DueDate: "2026-11-30"}, 2, true},
		{"10日後（月をまたぐ）", task.Task{DueDate: "2026-12-08"}, 10, true},
		{"年をまたぐ", task.Task{DueDate: "2027-01-02"}, 35, true},
		{"昨日", task.Task{DueDate: "2026-11-27"}, -1, true},
		{"3日前", task.Task{DueDate: "2026-11-25"}, -3, true},
		{"期限なし", task.Task{}, 0, false},
		{"日付が不正", task.Task{DueDate: "abc"}, 0, false},
		{"完了済みは対象外", task.Task{Status: task.StatusCompleted, DueDate: "2026-11-30"}, 0, false},
		{"処理済は対象", task.Task{Status: task.StatusProcessed, DueDate: "2026-11-30"}, 2, true},
	}

	for _, tt := range tests {
		got, ok := tt.task.DaysLeft(today)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("%s: got=(%d,%v), want=(%d,%v)", tt.name, got, ok, tt.want, tt.wantOK)
		}
	}
}

// 夏時間の切り替えをまたいでも、日数がずれない（1日が23時間の日があっても）
func TestDaysLeftAcrossDST(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("タイムゾーンのデータがありません")
	}

	saved := time.Local
	time.Local = ny
	t.Cleanup(func() { time.Local = saved })

	// 米国では 2026-03-08 に夏時間が始まる（この日は23時間）
	today := time.Date(2026, 3, 7, 18, 0, 0, 0, ny)
	for due, want := range map[string]int{"2026-03-07": 0, "2026-03-08": 1, "2026-03-09": 2, "2026-03-15": 8} {
		got, ok := task.Task{DueDate: due}.DaysLeft(today)
		if !ok || got != want {
			t.Errorf("%s: got=%d, want=%d", due, got, want)
		}
	}

	// 秋（2026-11-01 に終わる。この日は25時間）
	today = time.Date(2026, 10, 31, 18, 0, 0, 0, ny)
	for due, want := range map[string]int{"2026-11-01": 1, "2026-11-02": 2, "2026-10-30": -1} {
		got, _ := task.Task{DueDate: due}.DaysLeft(today)
		if got != want {
			t.Errorf("%s: got=%d, want=%d", due, got, want)
		}
	}
}

func TestUrgency(t *testing.T) {
	today := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)

	tests := []struct {
		due      string
		status   task.Status
		soonDays int
		want     task.Urgency
	}{
		{"2026-11-27", task.StatusTodo, 3, task.UrgencyOverdue},
		{"2026-11-01", task.StatusTodo, 3, task.UrgencyOverdue},
		{"2026-11-28", task.StatusTodo, 3, task.UrgencyToday},
		{"2026-11-29", task.StatusTodo, 3, task.UrgencySoon},
		{"2026-12-01", task.StatusTodo, 3, task.UrgencySoon}, // ちょうど3日後
		{"2026-12-02", task.StatusTodo, 3, task.UrgencyNone}, // 4日後は対象外
		{"2026-11-29", task.StatusTodo, 0, task.UrgencyNone}, // 0日なら「近い」は無効（今日・期限切れだけ）
		{"2026-11-28", task.StatusTodo, 0, task.UrgencyToday},
		{"2026-11-29", task.StatusTodo, 1, task.UrgencySoon},
		{"2026-11-30", task.StatusTodo, 1, task.UrgencyNone},
		{"", task.StatusTodo, 3, task.UrgencyNone},
		{"abc", task.StatusTodo, 3, task.UrgencyNone},
		{"2026-11-01", task.StatusCompleted, 3, task.UrgencyNone}, // 完了済みは強調しない
		{"2026-11-28", task.StatusCompleted, 3, task.UrgencyNone},
		{"2026-11-27", task.StatusProcessed, 3, task.UrgencyOverdue}, // 処理済は対象
	}

	for _, tt := range tests {
		got := task.Task{DueDate: tt.due, Status: tt.status}.Urgency(today, tt.soonDays)
		if got != tt.want {
			t.Errorf("due=%q status=%s soon=%d: got=%v, want=%v", tt.due, tt.status, tt.soonDays, got, tt.want)
		}
	}
}

// ---- 並べ替え ----

func titles(tasks []task.Task) string {
	var out []string
	for _, tk := range tasks {
		out = append(out, tk.Title)
	}
	return strings.Join(out, ",")
}

func sortSample() []task.Task {
	return []task.Task{
		{ID: 1, Title: "banana", Priority: task.PriorityLow, DueDate: "2026-12-05"},
		{ID: 2, Title: "Apple", Priority: task.PriorityHigh},
		{ID: 3, Title: "cherry", Priority: task.PriorityMedium, DueDate: "2026-12-01"},
		{ID: 4, Title: "あいう", Priority: task.PriorityHigh, DueDate: "2026-12-03"},
		{ID: 5, Title: "apple", Priority: task.PriorityLow},
		{ID: 6, Title: "date", Priority: task.PriorityHigh, DueDate: "abc"}, // 不正な日付は「期限なし」扱い
	}
}

func TestSortTasks(t *testing.T) {
	tests := []struct {
		key  task.SortKey
		want string
	}{
		// 追加した順のまま
		{task.SortManual, "banana,Apple,cherry,あいう,apple,date"},
		{"", "banana,Apple,cherry,あいう,apple,date"},
		{"unknown", "banana,Apple,cherry,あいう,apple,date"},
		// 高 → 中 → 低。同じ重要度の中では期限が早い順、期限なしは最後（同順位は元の並び）
		{task.SortPriority, "あいう,Apple,date,cherry,banana,apple"},
		// 期限が早い順。期限なしは最後で、その中は重要度順
		{task.SortDue, "cherry,あいう,banana,Apple,date,apple"},
		// 大文字小文字を区別せず、同じなら元の文字列の順
		{task.SortTitle, "Apple,apple,banana,cherry,date,あいう"},
	}

	for _, tt := range tests {
		tasks := sortSample()
		task.SortTasks(tasks, tt.key)

		if got := titles(tasks); got != tt.want {
			t.Errorf("%q:\n got=%s\nwant=%s", tt.key, got, tt.want)
		}
	}
}

func TestSortTasksIsStableAndDoesNotLoseTasks(t *testing.T) {
	var tasks []task.Task
	for i := 1; i <= 50; i++ {
		tasks = append(tasks, task.Task{ID: i, Title: "same", Priority: task.PriorityMedium})
	}

	for _, key := range task.SortKeys {
		sorted := slices.Clone(tasks)
		task.SortTasks(sorted, key)

		// 全て同順位なら、並びは変わらない（安定）
		for i := range sorted {
			if sorted[i].ID != i+1 {
				t.Fatalf("%q: 同順位の並びが変わりました: %d番目が ID=%d", key, i, sorted[i].ID)
			}
		}
	}

	// 空・1件でも問題なし
	task.SortTasks(nil, task.SortPriority)
	task.SortTasks([]task.Task{{ID: 1}}, task.SortDue)
}

func TestSortKeyHelpers(t *testing.T) {
	for _, k := range task.SortKeys {
		if !k.Valid() || k.Label() == "" || k.Description() == "" {
			t.Errorf("%q: 表示名・説明が必要です", k)
		}
	}
	if task.SortKey("").Valid() || task.SortKey("nope").Valid() {
		t.Error("不正な基準が有効になっています")
	}

	for in, want := range map[string]task.SortKey{
		"priority": task.SortPriority, " DUE ": task.SortDue, "Title": task.SortTitle, "manual": task.SortManual,
	} {
		if got, ok := task.ParseSortKey(in); !ok || got != want {
			t.Errorf("%q: got=%q ok=%v", in, got, ok)
		}
	}
	for _, in := range []string{"", "date", "nope"} {
		if _, ok := task.ParseSortKey(in); ok {
			t.Errorf("%q: エラーを期待しました", in)
		}
	}
}

// 同順位のタスクは、元の並びを保つ（安定）。同順位が入り混じっていても崩れない。
func TestSortTasksKeepsOriginalOrderWithinTies(t *testing.T) {
	priorities := []task.Priority{task.PriorityHigh, task.PriorityMedium, task.PriorityLow}

	var tasks []task.Task
	for i := 1; i <= 300; i++ {
		// 重要度が入り混じるように並べる（ID が元の並びを表す）
		tasks = append(tasks, task.Task{ID: i, Title: "t", Priority: priorities[(i*7)%3]})
	}

	task.SortTasks(tasks, task.SortPriority)

	lastID := map[task.Priority]int{}
	lastRank := -1
	for _, tk := range tasks {
		if rank := map[task.Priority]int{task.PriorityHigh: 0, task.PriorityMedium: 1, task.PriorityLow: 2}[tk.Priority]; rank < lastRank {
			t.Fatalf("重要度順になっていません: %+v", tk)
		} else {
			lastRank = rank
		}
		if tk.ID < lastID[tk.Priority] {
			t.Fatalf("同じ重要度の中で元の並びが崩れました: ID=%d の前に ID=%d", tk.ID, lastID[tk.Priority])
		}
		lastID[tk.Priority] = tk.ID
	}
}

// タイトル順は大文字小文字を区別しない（大文字で始まるものが小文字より前に固まらない）
func TestSortTitleIsCaseInsensitive(t *testing.T) {
	tasks := []task.Task{
		{ID: 1, Title: "banana"}, {ID: 2, Title: "Zebra"}, {ID: 3, Title: "apple"}, {ID: 4, Title: "Cherry"},
	}
	task.SortTasks(tasks, task.SortTitle)

	if got := titles(tasks); got != "apple,banana,Cherry,Zebra" {
		t.Fatalf("got=%s", got)
	}
}
