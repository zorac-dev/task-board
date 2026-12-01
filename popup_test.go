package main

import (
	"learning-go/task"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func pasteMsg(s string) tea.PasteMsg { return tea.PasteMsg{Content: s} }

// 画面全体を、装飾を除いた行ごとに返す
func screenLines(t *testing.T, m model) []string {
	t.Helper()
	return strings.Split(ansi.Strip(m.View().Content), "\n")
}

// s を含む最初の行の番号と、その行内での表示上の列を返す
func locate(t *testing.T, lines []string, s string) (row, col int) {
	t.Helper()
	for i, l := range lines {
		if idx := strings.Index(l, s); idx >= 0 {
			return i, ansi.StringWidth(l[:idx])
		}
	}
	t.Fatalf("%q が見つかりません:\n%s", s, strings.Join(lines, "\n"))
	return
}

func countOf(lines []string, s string) int {
	n := 0
	for _, l := range lines {
		n += strings.Count(l, s)
	}
	return n
}

// ---- 表示 ----

func TestPopupOverlaysBoard(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	lines := screenLines(t, pressAll(m, char("a")))
	out := strings.Join(lines, "\n")

	// タイトルが枠線に埋め込まれている
	if !strings.Contains(out, "╭─ Add Task ─") {
		t.Errorf("タイトルが枠線に出ていません:\n%s", out)
	}
	for _, label := range []string{"Title", "Status", "Priority", "Due date", "Memo"} {
		if !strings.Contains(out, label) {
			t.Errorf("項目 %q がありません", label)
		}
	}

	// 背景のカンバン・詳細・タイマー・ヘッダーが残っている
	for _, want := range []string{"Task Manager", "未着手 (2)", "処理中 (1)", "完了 (1)", "Title : A", "FOCUS", "Enter Save"} {
		if !strings.Contains(out, want) {
			t.Errorf("背景の %q が消えています:\n%s", want, out)
		}
	}
}

func TestPopupIsCentered(t *testing.T) {
	for _, sz := range [][2]int{{100, 30}, {120, 50}, {80, 24}, {80, 15}, {81, 16}} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m.width, m.height = sz[0], sz[1]

		lines := screenLines(t, pressAll(m, char("a")))
		row, col := locate(t, lines, "╭─ Add Task")

		popupW := min(popupMaxWidth, sz[0]-4)
		if wantCol := (sz[0] - popupW) / 2; col != wantCol {
			t.Errorf("%dx%d: 左端 col=%d, want=%d", sz[0], sz[1], col, wantCol)
		}
		if wantRow := (sz[1] - popupLines) / 2; row != wantRow {
			t.Errorf("%dx%d: 上端 row=%d, want=%d", sz[0], sz[1], row, wantRow)
		}
	}
}

func TestPopupEditShowsExistingValues(t *testing.T) {
	tasks := sampleTasks()
	tasks[0].DueDate = "2026-12-24"
	tasks[0].Memo = "メモです"
	m, _ := newTimerTestModel(t, tasks)

	out := strings.Join(screenLines(t, pressAll(m, char("e"))), "\n")

	for _, want := range []string{"╭─ Edit Task ─", "A", "未着手", "高", "2026-12-24", "メモです"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Add Task") {
		t.Errorf("編集なのに Add Task と出ています")
	}
}

// 選択中の項目にだけ「> 」の目印が付く
// （選択項目の「< 未着手 >」の閉じ括弧と区別するため、枠線の直後の目印を数える）
func TestPopupFocusMarker(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	labels := []string{"Title", "Status", "Priority", "Due date", "Memo"}

	for _, focused := range labels {
		lines := screenLines(t, m)
		out := strings.Join(lines, "\n")

		if got := countOf(lines, "│ > "); got != 1 {
			t.Errorf("%s 選択中: 目印の数=%d, want=1", focused, got)
		}
		if !strings.Contains(out, "│ > "+focused) {
			t.Errorf("%s に目印がありません:\n%s", focused, out)
		}
		m = pressAll(m, keyTab)
	}
}

func TestPopupPlaceholdersAndChoices(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	// Title 選択中：Title は入力待ち（プレースホルダー無し）、他は薄い案内が出る
	out := strings.Join(screenLines(t, m), "\n")
	if strings.Contains(out, "(required)") {
		t.Errorf("選択中の Title にプレースホルダーは出さないはず")
	}
	for _, want := range []string{"YYYY-MM-DD", "(optional)"} {
		if !strings.Contains(out, want) {
			t.Errorf("プレースホルダー %q がありません", want)
		}
	}
	if strings.Contains(out, "< 未着手 >") || strings.Contains(out, "< 中 >") {
		t.Errorf("選択中でない項目に < > が付いています")
	}

	// Status 選択中：< > で囲まれる。Title は空なので (required) が出る
	m = pressAll(m, keyTab)
	out = strings.Join(screenLines(t, m), "\n")
	if !strings.Contains(out, "< 未着手 >") || !strings.Contains(out, "(required)") {
		t.Errorf("Status 選択中の表示:\n%s", out)
	}

	// Priority 選択中、右キーで変わる
	m = pressAll(m, keyTab, keyRight)
	if out := strings.Join(screenLines(t, m), "\n"); !strings.Contains(out, "< 低 >") {
		t.Errorf("Priority が切り替わって表示されていません:\n%s", out)
	}
}

func TestPopupHintsFollowFocus(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	wants := []string{"Required", "Space: pick from list", "Space: pick from list", "Space: calendar", "Optional note"}
	for i, want := range wants {
		if out := strings.Join(screenLines(t, m), "\n"); !strings.Contains(out, want) {
			t.Errorf("項目%d のヒント %q がありません:\n%s", i, want, out)
		}
		m = pressAll(m, keyTab)
	}
}

// エラーはポップアップの中に1回だけ出る（背景の下部と二重にならない）
func TestPopupShowsErrorInside(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyEnter) // タイトル未入力で保存

	lines := screenLines(t, m)

	if got := countOf(lines, "Title is required"); got != 1 {
		t.Fatalf("エラーの表示回数=%d, want=1:\n%s", got, strings.Join(lines, "\n"))
	}

	// ポップアップの枠の内側にある（行の左右に枠線がある）
	row, _ := locate(t, lines, "! Title is required")
	if !strings.Contains(lines[row], "│") || strings.Count(lines[row], "│") < 3 {
		t.Errorf("エラーがポップアップの外に出ています: %q", lines[row])
	}

	// 次のキー入力で消える
	m = pressAll(m, char("x"))
	if out := strings.Join(screenLines(t, m), "\n"); strings.Contains(out, "Title is required") {
		t.Errorf("エラーが消えていません")
	}
}

func TestPopupLongInputStaysInsideBox(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	next, _ := m.Update(pasteMsg(strings.Repeat("あ", 40) + "END"))
	m = next.(model)

	lines := screenLines(t, m)
	row, _ := locate(t, lines, "> Title")

	if !strings.Contains(lines[row], "…") || !strings.Contains(lines[row], "END") {
		t.Errorf("長い入力は末尾側を表示するはず: %q", lines[row])
	}
	if strings.Count(lines[row], "│") < 3 {
		t.Errorf("枠からはみ出しています: %q", lines[row])
	}
}

// ---- 閉じたとき ----

func TestPopupClosesOnCancelAndSave(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"), char("x"), keyEsc)
	if out := strings.Join(screenLines(t, m), "\n"); strings.Contains(out, "Add Task") {
		t.Errorf("Esc でポップアップが閉じていません")
	}

	m = pressAll(m, char("a"), char("新"), char("規"), keyEnter)
	out := strings.Join(screenLines(t, m), "\n")
	if strings.Contains(out, "Add Task") {
		t.Errorf("保存後にポップアップが閉じていません")
	}
	if !strings.Contains(out, "新規") {
		t.Errorf("保存したタスクが背景のボードに出ていません")
	}
}

// ---- 形が崩れない ----

// 箱の4辺が、背景の全角文字の上でも欠けずに描かれている
func TestPopupBoxIsIntact(t *testing.T) {
	tasks := manyTasks(20)
	for i := range tasks {
		tasks[i].Title = "日本語のタイトルその" + strings.Repeat("あ", i%5)
	}

	// 幅を奇数・偶数と変えて、全角文字の途中に箱の境界が来るようにする
	for w := 80; w <= 95; w++ {
		for _, h := range []int{15, 16, 24, 40} {
			m, _ := newTimerTestModel(t, tasks)
			m.width, m.height = w, h
			m = pressAll(m, char("a"))

			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != h {
				t.Fatalf("%dx%d: 行数=%d", w, h, len(lines))
			}

			popupW := min(popupMaxWidth, w-4)
			x, y := (w-popupW)/2, (h-popupLines)/2

			for i, l := range lines {
				if sw := ansi.StringWidth(l); sw > w {
					t.Fatalf("%dx%d: %d行目が幅を超えています: %d", w, h, i, sw)
				}
			}

			for row := y; row < y+popupLines; row++ {
				line := ansi.Strip(lines[row])
				left := ansi.Cut(line, x, x+1)
				right := ansi.Cut(line, x+popupW-1, x+popupW)

				var wantL, wantR string
				switch row {
				case y:
					wantL, wantR = "╭", "╮"
				case y + popupLines - 1:
					wantL, wantR = "╰", "╯"
				default:
					wantL, wantR = "│", "│"
				}
				if left != wantL || right != wantR {
					t.Fatalf("%dx%d: %d行目の箱の左右が欠けています: %q %q\n%s", w, h, row, left, right, line)
				}
			}
		}
	}
}

func TestFormHelpAlwaysShowsSaveAndCancel(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	for _, w := range []int{minWidth, 80, 90, 100, 200} {
		m.width, m.height = w, 30
		help := ansi.Strip(m.formHelp())

		if ansi.StringWidth(help) > w {
			t.Errorf("幅%d: ヘルプがはみ出しています: %d", w, ansi.StringWidth(help))
		}
		if !strings.Contains(help, "Enter Save") || !strings.HasSuffix(help, "Esc Cancel") {
			t.Errorf("幅%d: ヘルプが途中で切れています: %q", w, help)
		}
	}

	m.width = 200
	if help := m.formHelp(); !strings.Contains(help, "Ctrl+U Clear") {
		t.Errorf("幅が広いときは詳しいヘルプのはず: %q", help)
	}

	// 実際の画面の最終行にも出ている
	m.width, m.height = minWidth, 20
	lines := screenLines(t, pressAll(m, char("a")))
	if last := lines[len(lines)-1]; !strings.Contains(last, "Esc Cancel") {
		t.Errorf("最終行が切れています: %q", last)
	}
}

// 見た目の変更で、フォームの入力・保存の動作が変わっていない
func TestPopupDoesNotChangeBehavior(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"), char("買"), keyTab, keyRight, keyTab, keyRight, keyTab)
	m = pressAll(m, char("2"), char("0"), char("2"), char("6"), char("-"), char("1"), char("2"), char("-"), char("2"), char("4"))
	m = pressAll(m, keyTab, char("メ"), char("モ"), keyEnter)

	added := m.tasks[len(m.tasks)-1]
	want := task.Task{ID: 5, Title: "買", Status: task.StatusInProgress, Priority: task.PriorityLow, DueDate: "2026-12-24", Memo: "メモ"}
	if added != want {
		t.Fatalf("got=%+v\nwant=%+v", added, want)
	}
}
