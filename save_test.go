package main

import (
	"encoding/json"
	"learning-go/task"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSaveEmptyTasks(t *testing.T) {

	//空のタスク
	tasks := []task.Task{}

	// 保存先のパスを作成
	path := filepath.Join(t.TempDir(), "tasks.json")

	err := saveTasks(path, tasks)
	if err != nil {
		t.Fatalf("保存に失敗しました: %v", err)
	}

	// ファイル読み込み
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ファイル読み込みに失敗しました: %v", err)
	}

	// JSONをGoのスライスに変換
	var got []task.Task
	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatalf("JSONの変換に失敗しました: %v", err)
	}

	// 保存したデータと比較
	if len(got) != len(tasks) {
		t.Fatalf("タスク数が一致しません: got=%d, want=%d", len(got), len(tasks))
	}

}

func TestSaveTasks(t *testing.T) {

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

	// 保存先のパスを作成
	path := filepath.Join(t.TempDir(), "tasks.json")

	err := saveTasks(path, tasks)
	if err != nil {
		t.Fatalf("保存に失敗しました: %v", err)
	}

	// ファイル読み込み
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ファイル読み込みに失敗しました: %v", err)
	}

	// JSONをGoのスライスに変換
	var got []task.Task
	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatalf("JSONの変換に失敗しました: %v", err)
	}

	// 保存したデータと比較
	if len(got) != len(tasks) {
		t.Fatalf("タスク数が一致しません: got=%d, want=%d", len(got), len(tasks))
	}
	if !slices.Equal(got, tasks) {
		t.Fatalf("保存したデータと一致しません")
	}
}

// 存在しないディレクトリへの保存はエラーになる
func TestSaveTasksError(t *testing.T) {

	tasks := []task.Task{
		{ID: 1, Title: "Learn Go", Status: task.StatusCompleted, Priority: task.PriorityHigh},
		{ID: 2, Title: "Build TUI", Status: task.StatusTodo, Priority: task.PriorityMedium},
	}

	// 保存先のパスを作成
	path := filepath.Join(t.TempDir(), "not-exists", "tasks.json")

	err := saveTasks(path, tasks)
	if err == nil {
		t.Fatalf("エラー発生を期待してましたが成功しました")
	}
}

// nilスライスを保存しても "null" ではなく空配列になる
func TestSaveNilTasks(t *testing.T) {

	path := filepath.Join(t.TempDir(), "tasks.json")

	if err := saveTasks(path, nil); err != nil {
		t.Fatalf("保存に失敗しました: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ファイル読み込みに失敗しました: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != "[]" {
		t.Fatalf("got=%q, want=%q", got, "[]")
	}
}

// 保存後に一時ファイルが残らない
func TestSaveLeavesNoTempFiles(t *testing.T) {

	dir := t.TempDir()
	path := filepath.Join(dir, "tasks.json")

	for i := 0; i < 3; i++ {
		if err := saveTasks(path, []task.Task{{ID: i + 1, Title: "x"}}); err != nil {
			t.Fatalf("保存に失敗しました: %v", err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "tasks.json" {
		t.Fatalf("ディレクトリ内が想定外です: %v", entries)
	}
}

func TestLoadTasks(t *testing.T) {

	dir := t.TempDir()

	t.Run("ファイルが無ければ空", func(t *testing.T) {
		got, err := loadTasks(filepath.Join(dir, "none.json"))
		if err != nil || len(got) != 0 {
			t.Fatalf("got=%v, err=%v", got, err)
		}
	})

	t.Run("空ファイルは空", func(t *testing.T) {
		p := filepath.Join(dir, "empty.json")
		os.WriteFile(p, []byte("  \n"), 0644)
		got, err := loadTasks(p)
		if err != nil || len(got) != 0 {
			t.Fatalf("got=%v, err=%v", got, err)
		}
	})

	t.Run("壊れたJSONはエラー", func(t *testing.T) {
		p := filepath.Join(dir, "broken.json")
		os.WriteFile(p, []byte("{not json"), 0644)
		if _, err := loadTasks(p); err == nil {
			t.Fatal("エラーを期待しました")
		}
	})

	t.Run("不正な値は補正される", func(t *testing.T) {
		p := filepath.Join(dir, "bad.json")
		os.WriteFile(p, []byte(`[{"ID":5,"Title":"a","Status":"???","Priority":""}]`), 0644)
		got, err := loadTasks(p)
		if err != nil || len(got) != 1 {
			t.Fatalf("got=%v, err=%v", got, err)
		}
		if got[0].Status != task.StatusTodo || got[0].Priority != task.PriorityMedium {
			t.Fatalf("補正されていません: %+v", got[0])
		}
	})
}
