package task

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

// ステータス
type Status string

const (
	StatusTodo       Status = "未着手"
	StatusInProgress Status = "処理中"
	StatusProcessed  Status = "処理済"
	StatusCompleted  Status = "完了"
)

// 重要度
type Priority string

const (
	PriorityHigh   Priority = "高"
	PriorityMedium Priority = "中"
	PriorityLow    Priority = "低"
)

// 期限日のフォーマット
const DateLayout = "2006-01-02"

// タスク
type Task struct {
	ID       int
	Title    string
	Status   Status
	Priority Priority
	DueDate  string
	Memo     string

	// ポモドーロ（集中）を最後までやり切った回数。
	// 0 のときは保存しない（既存の tasks.json と互換を保つため）。
	Pomodoros int `json:"Pomodoros,omitempty"`
}

// 定義済みのステータスか
func (s Status) Valid() bool {
	switch s {
	case StatusTodo, StatusInProgress, StatusProcessed, StatusCompleted:
		return true
	}
	return false
}

// 定義済みの重要度か
func (p Priority) Valid() bool {
	switch p {
	case PriorityHigh, PriorityMedium, PriorityLow:
		return true
	}
	return false
}

// ステータス毎のマップ
func GroupByStatus(tasks []Task) map[Status][]Task {

	grouped := map[Status][]Task{
		StatusTodo:       {},
		StatusInProgress: {},
		StatusProcessed:  {},
		StatusCompleted:  {},
	}

	for _, task := range tasks {
		grouped[task.Status] = append(grouped[task.Status], task)
	}

	return grouped

}

// 期限日の入力チェック。空文字は「期限なし」として許可する。
// 正しい場合は整形済みの文字列(YYYY-MM-DD)を返す。
func ValidateDueDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}

	d, err := time.ParseInLocation(DateLayout, s, time.Local)
	if err != nil {
		return "", errors.New("Due date must be YYYY-MM-DD (e.g. 2026-12-01)")
	}

	return d.Format(DateLayout), nil
}

// 期限までの日数（今日=0、明日=1、昨日=-1）。
// 期限なし・日付不正・完了済みのときは ok=false。
func (t Task) DaysLeft(today time.Time) (days int, ok bool) {
	if t.Status == StatusCompleted || t.DueDate == "" {
		return 0, false
	}

	due, err := time.ParseInLocation(DateLayout, t.DueDate, time.Local)
	if err != nil {
		return 0, false
	}

	return daysBetween(today, due), true
}

// 2つの日付の差（暦の上での日数）。夏時間で1日が23時間・25時間になる日があっても
// ずれないよう、日付だけを取り出して UTC の正午どうしで比べる。
func daysBetween(from, to time.Time) int {
	f := time.Date(from.Year(), from.Month(), from.Day(), 12, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 12, 0, 0, 0, time.UTC)

	return int(math.Round(t.Sub(f).Hours() / 24))
}

// 期限切れか（完了済み・期限なし・日付不正は対象外）。当日は期限切れにしない。
func (t Task) Overdue(today time.Time) bool {
	days, ok := t.DaysLeft(today)
	return ok && days < 0
}

// 期限の緊急度
type Urgency int

const (
	UrgencyNone    Urgency = iota // 期限なし・まだ先・完了済み
	UrgencySoon                   // 期限が近い（明日〜soonDays 日後）
	UrgencyToday                  // 今日が期限
	UrgencyOverdue                // 期限切れ
)

// 緊急度を返す。soonDays 日以内（今日・期限切れを除く）を「近い」とする。
func (t Task) Urgency(today time.Time, soonDays int) Urgency {
	days, ok := t.DaysLeft(today)

	switch {
	case !ok:
		return UrgencyNone
	case days < 0:
		return UrgencyOverdue
	case days == 0:
		return UrgencyToday
	case days <= soonDays:
		return UrgencySoon
	}

	return UrgencyNone
}

// 次に採番するID（最大ID + 1、最小は1）
func NextID(tasks []Task) int {
	next := 1
	for _, t := range tasks {
		if t.ID >= next {
			next = t.ID + 1
		}
	}
	return next
}

// ファイルから読み込んだデータを安全な状態に整える。
//   - 未知のステータス → 未着手（どの列にも表示されず消えてしまうのを防ぐ）
//   - 未知の重要度     → 中
//   - 0以下・重複のID  → 新しいIDを採番（IDで選択タスクを特定しているため）
//   - 負のポモドーロ回数 → 0
func Normalize(tasks []Task) []Task {
	next := NextID(tasks)
	seen := make(map[int]bool, len(tasks))

	for i := range tasks {
		if !tasks[i].Status.Valid() {
			tasks[i].Status = StatusTodo
		}
		if !tasks[i].Priority.Valid() {
			tasks[i].Priority = PriorityMedium
		}
		if tasks[i].Pomodoros < 0 {
			tasks[i].Pomodoros = 0
		}
		if tasks[i].ID <= 0 || seen[tasks[i].ID] {
			tasks[i].ID = next
			next++
		}
		seen[tasks[i].ID] = true
	}

	return tasks
}

// ---- 並べ替え ----

// 並べ替えの基準（各ステータスの列の中での順序）
type SortKey string

const (
	SortManual   SortKey = "manual"   // 追加した順（並べ替えない）
	SortPriority SortKey = "priority" // 重要度が高い順
	SortDue      SortKey = "due"      // 期限が近い順
	SortTitle    SortKey = "title"    // タイトル順
)

// 選べる基準（メニューに並ぶ順）
var SortKeys = []SortKey{SortManual, SortPriority, SortDue, SortTitle}

func (k SortKey) Valid() bool {
	return slices.Contains(SortKeys, k)
}

// 画面に表示する名前
func (k SortKey) Label() string {
	switch k {
	case SortPriority:
		return "Priority"
	case SortDue:
		return "Due date"
	case SortTitle:
		return "Title"
	}
	return "Manual"
}

// 画面の説明
func (k SortKey) Description() string {
	switch k {
	case SortPriority:
		return "high first"
	case SortDue:
		return "earliest first"
	case SortTitle:
		return "alphabetical"
	}
	return "added order"
}

// 文字列から基準を求める（大文字小文字・前後の空白は無視）
func ParseSortKey(s string) (SortKey, bool) {
	k := SortKey(strings.ToLower(strings.TrimSpace(s)))
	return k, k.Valid()
}

// 重要度の順位（小さいほど先）
func priorityRank(p Priority) int {
	switch p {
	case PriorityHigh:
		return 0
	case PriorityMedium:
		return 1
	case PriorityLow:
		return 2
	}
	return 3
}

// 期限の比較。期限がある（日付として正しい）ものを先に、早い順。無いものは最後。
func compareDue(a, b Task) int {
	_, errA := time.Parse(DateLayout, a.DueDate)
	_, errB := time.Parse(DateLayout, b.DueDate)

	switch {
	case errA != nil && errB != nil:
		return 0
	case errA != nil:
		return 1
	case errB != nil:
		return -1
	}

	return strings.Compare(a.DueDate, b.DueDate) // YYYY-MM-DD は文字列順が日付順
}

// 並べ替える。同順位のものは元の並びを保つ（安定）。
// 基準が manual・不明なときは何もしない。
func SortTasks(tasks []Task, key SortKey) {
	var compare func(a, b Task) int

	switch key {
	case SortPriority:
		compare = func(a, b Task) int {
			return cmp.Or(
				cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)),
				compareDue(a, b),
			)
		}
	case SortDue:
		compare = func(a, b Task) int {
			return cmp.Or(
				compareDue(a, b),
				cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)),
			)
		}
	case SortTitle:
		compare = func(a, b Task) int {
			return cmp.Or(
				strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)),
				strings.Compare(a.Title, b.Title),
			)
		}
	default:
		return
	}

	slices.SortStableFunc(tasks, compare)
}
