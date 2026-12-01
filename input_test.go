package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	keyHome   = tea.KeyPressMsg{Code: tea.KeyHome}
	keyEnd    = tea.KeyPressMsg{Code: tea.KeyEnd}
	keyDelete = tea.KeyPressMsg{Code: tea.KeyDelete}
)

func TestFormCursorMovesWithArrowKeys(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = typeText(pressAll(m, char("a")), "あいう")

	// ← で戻って、途中に入力する
	m = pressAll(m, keyLeft, keyLeft)
	m = typeText(m, "X")
	if m.formTask.Title != "あXいう" {
		t.Fatalf("途中への入力: %q", m.formTask.Title)
	}

	// 入力した文字の後ろにカーソルが残る
	m = typeText(m, "Y")
	if m.formTask.Title != "あXYいう" {
		t.Fatalf("続けて入力: %q", m.formTask.Title)
	}

	// Backspace はカーソルの左、Delete はカーソルの位置の文字
	m = pressAll(m, keyBackspace)
	if m.formTask.Title != "あXいう" {
		t.Fatalf("Backspace: %q", m.formTask.Title)
	}
	m = pressAll(m, keyDelete)
	if m.formTask.Title != "あXう" {
		t.Fatalf("Delete: %q", m.formTask.Title)
	}

	// Home / End
	m = pressAll(m, keyHome)
	m = typeText(m, "<")
	m = pressAll(m, keyEnd)
	m = typeText(m, ">")
	if m.formTask.Title != "<あXう>" {
		t.Fatalf("Home/End: %q", m.formTask.Title)
	}

	// → は末尾で止まる
	m = pressAll(m, keyRight, keyRight)
	m = typeText(m, "!")
	if m.formTask.Title != "<あXう>!" {
		t.Fatalf("末尾で止まるはず: %q", m.formTask.Title)
	}
}

func TestFormCursorResetsWhenFieldChanges(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = typeText(pressAll(m, char("a")), "abc")
	m = pressAll(m, keyLeft, keyLeft) // タイトルの途中

	// 項目を一周して戻ると、カーソルは末尾
	m = pressAll(m, keyTab, keyTab, keyTab, keyTab, keyTab)
	if m.formField != fieldTitle || m.formTail != 0 {
		t.Fatalf("field=%v tail=%d", m.formField, m.formTail)
	}
	m = typeText(m, "d")
	if m.formTask.Title != "abcd" {
		t.Fatalf("末尾に入力されるはず: %q", m.formTask.Title)
	}
}

func TestFormEditStartsAtEnd(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = typeText(pressAll(m, char("e")), "x") // タスク A を編集
	if m.formTask.Title != "Ax" {
		t.Fatalf("編集は末尾から: %q", m.formTask.Title)
	}
}

func TestFormLeftRightStillChangeChoices(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab) // Status
	before := m.formTask.Status
	m = pressAll(m, keyRight)
	if m.formTask.Status == before {
		t.Fatal("ステータスの項目では →で値が変わるはず")
	}
	m = pressAll(m, keyLeft)
	if m.formTask.Status != before {
		t.Fatal("←で元に戻るはず")
	}
}

func TestDueDateFieldIsEditable(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keyTab, keyTab) // Due date
	m = typeText(m, "2026-12-3")
	m = pressAll(m, keyLeft)
	m = typeText(m, "0")
	if m.formTask.DueDate != "2026-12-03" {
		t.Fatalf("期限日の途中に入力: %q", m.formTask.DueDate)
	}
}

func TestPasteInsertsAtCursor(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = typeText(pressAll(m, char("a")), "あう")
	m = pressAll(m, keyLeft)

	next, _ := m.Update(tea.PasteMsg{Content: "い\n"})
	m = next.(model)
	if m.formTask.Title != "あい う" {
		t.Fatalf("貼り付けはカーソル位置に入る（改行は空白）: %q", m.formTask.Title)
	}
}

func TestSettingsCursorMovesWithArrowKeys(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"), keyCtrlU)

	m = typeText(m, "123")
	m = pressAll(m, keyLeft, keyLeft)
	m = typeText(m, "9")
	if m.settings.values[setFocus] != "1923" {
		t.Fatalf("途中への入力: %q", m.settings.values[setFocus])
	}

	m = pressAll(m, keyHome, keyDelete)
	if m.settings.values[setFocus] != "923" {
		t.Fatalf("Delete: %q", m.settings.values[setFocus])
	}

	m = pressAll(m, keyEnd, keyBackspace)
	if m.settings.values[setFocus] != "92" {
		t.Fatalf("End + Backspace: %q", m.settings.values[setFocus])
	}

	// 項目を移るとカーソルは末尾
	m = pressAll(m, keyTab, keyTab)
	if m.settings.tail != 0 {
		t.Fatalf("tail=%d", m.settings.tail)
	}
}

// 文字を入力している間だけ、端末のカーソルを出す（IME の変換中の文字をその位置に出すため）
func TestTerminalCursorOnlyWhileTyping(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	if m.View().Cursor != nil {
		t.Error("通常画面ではカーソルを出さないはず")
	}

	m = pressAll(m, char("a"))
	if m.View().Cursor == nil {
		t.Error("タイトル入力中はカーソルを出すはず")
	}

	if got := pressAll(m, keyTab).View().Cursor; got != nil {
		t.Error("ステータス（選択項目）ではカーソルを出さないはず")
	}
	if got := pressAll(m, keyTab, keySpace).View().Cursor; got != nil {
		t.Error("メニューを開いている間はカーソルを出さないはず")
	}
	if got := pressAll(m, keyTab, keyTab, keyTab, keySpace).View().Cursor; got != nil {
		t.Error("カレンダーを開いている間はカーソルを出さないはず")
	}
	if got := pressAll(m, keyEsc).View().Cursor; got != nil {
		t.Error("フォームを閉じたらカーソルを消すはず")
	}

	s := pressAll(newTestModel(t, sampleTasks()), char("t"))
	if s.View().Cursor == nil {
		t.Error("設定画面の文字入力項目ではカーソルを出すはず")
	}
	if got := pressAll(s, keyTab, keyTab, keyTab, keyTab).View().Cursor; got != nil {
		t.Error("設定画面の切り替え項目ではカーソルを出さないはず")
	}

	small := m
	small.width, small.height = 40, 10
	if small.View().Cursor != nil {
		t.Error("画面が小さいときはカーソルを出さないはず")
	}
}

// 疑似カーソル（反転した空白）は描かない
func TestNoFakeCursorInText(t *testing.T) {
	m := typeText(pressAll(newTestModel(t, sampleTasks()), char("a")), "abc")

	raw := m.View().Content
	if strings.Contains(raw, "\x1b[7m") {
		t.Errorf("反転表示の疑似カーソルが残っています: %q", raw)
	}
	if out := ansi.Strip(raw); !strings.Contains(out, "abc") {
		t.Errorf("入力中の文字が表示されていません:\n%s", out)
	}
}

// 長い文字列でも、カーソルの周りが表示される
func TestLongTitleShowsAroundCursor(t *testing.T) {
	m := pressAll(newTestModel(t, sampleTasks()), char("a"))
	m = typeText(m, strings.Repeat("あ", 60)+"END")
	if out := strings.Join(screenLines(t, m), "\n"); !strings.Contains(out, "END") {
		t.Fatalf("末尾が見えません:\n%s", out)
	}

	m = pressAll(m, keyHome)
	if out := strings.Join(screenLines(t, m), "\n"); strings.Contains(out, "END") || !strings.Contains(out, "あ") {
		t.Fatalf("先頭が見えるはず:\n%s", out)
	}
}
