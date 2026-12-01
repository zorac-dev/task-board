package task_test

import (
	"learning-go/task"
	"testing"
)

func TestGroupByStatus(t *testing.T) {

	tasks := []task.Task{
		{
			ID:       1,
			Title:    "Go学習",
			Status:   task.StatusTodo,
			Priority: task.PriorityHigh,
			DueDate:  "2026-12-01",
			Memo:     "Goの基本文法を復習する",
		},
		{
			ID:       2,
			Title:    "TUI開発",
			Status:   task.StatusInProgress,
			Priority: task.PriorityMedium,
			DueDate:  "2026-12-05",
			Memo:     "Bubble Teaでカンバンアプリを開発する",
		},
		{
			ID:       3,
			Title:    "JSON保存",
			Status:   task.StatusProcessed,
			Priority: task.PriorityLow,
			DueDate:  "2026-11-28",
			Memo:     "保存と読み込みの実装が完了",
		},
		{
			ID:       4,
			Title:    "環境構築",
			Status:   task.StatusCompleted,
			Priority: task.PriorityMedium,
			DueDate:  "2026-11-25",
			Memo:     "GoとVS Codeの開発環境構築",
		},
	}

	grouped := task.GroupByStatus(tasks)

	tests := []struct {
		status task.Status
		want   int
		id     int
	}{
		{task.StatusTodo, 1, 1},
		{task.StatusInProgress, 1, 2},
		{task.StatusProcessed, 1, 3},
		{task.StatusCompleted, 1, 4},
	}

	for _, tt := range tests {
		got := len(grouped[tt.status])

		if got != tt.want {
			t.Errorf(
				"status=%s: got=%d, want=%d",
				tt.status,
				got,
				tt.want,
			)
			continue
		}
		if grouped[tt.status][0].ID != tt.id {
			t.Errorf(
				"status=%s: ID got=%d, want=%d",
				tt.status,
				grouped[tt.status][0].ID,
				tt.id,
			)
		}
	}

}

func TestEmptyGroupByStatus(t *testing.T) {

	tasks := []task.Task{}

	grouped := task.GroupByStatus(tasks)

	if len(grouped) != 4 {
		t.Fatalf("グループ化の結果が正しくありません: got=%d, want=4", len(grouped))
	}
}
