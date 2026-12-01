package main

import (
	"learning-go/task"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ---- 共通ヘルパー ----

// 画面上の箱 (x, y, w, h) の四隅と四辺が欠けずに描かれているか
func assertBoxAt(t *testing.T, content string, x, y, w, h int, ctx string) {
	t.Helper()

	lines := strings.Split(content, "\n")
	if y+h > len(lines) {
		t.Fatalf("%s: 箱が画面の外です (y=%d h=%d 行数=%d)", ctx, y, h, len(lines))
	}

	for row := y; row < y+h; row++ {
		line := ansi.Strip(lines[row])
		left := ansi.Cut(line, x, x+1)
		right := ansi.Cut(line, x+w-1, x+w)

		wantL, wantR := "│", "│"
		switch row {
		case y:
			wantL, wantR = "╭", "╮"
		case y + h - 1:
			wantL, wantR = "╰", "╯"
		}
		if left != wantL || right != wantR {
			t.Fatalf("%s: %d行目の箱の左右が欠けています: %q %q\n%s", ctx, row, left, right, line)
		}
	}
}

func assertFits(t *testing.T, content string, w, h int, ctx string) {
	t.Helper()

	lines := strings.Split(content, "\n")
	if len(lines) > h {
		t.Errorf("%s: 行数が端末の高さを超えています: %d > %d", ctx, len(lines), h)
	}
	for i, l := range lines {
		if sw := ansi.StringWidth(l); sw > w {
			t.Errorf("%s: %d行目が端末の幅を超えています: %d > %d", ctx, i, sw, w)
		}
	}
}

func typeText(m model, s string) model {
	for _, r := range s {
		m, _ = press(m, char(string(r)))
	}
	return m
}

// フォームポップアップの位置と大きさ
func formBox(w, h int) (x, y, bw, bh int) {
	bw = min(popupMaxWidth, w-4)
	return (w - bw) / 2, (h - popupLines) / 2, bw, popupLines
}

// 設定ポップアップの位置と大きさ（項目が多いので、フォームより縦に長い）
func settingsBox(w, h int) (x, y, bw, bh int) {
	bw = min(popupMaxWidth, w-4)
	return (w - bw) / 2, (h - settingsLines) / 2, bw, settingsLines
}

func tabs(n int) []tea.KeyPressMsg {
	keys := make([]tea.KeyPressMsg, n)
	for i := range keys {
		keys[i] = keyTab
	}
	return keys
}

// ---- 1. 各ステータスが枠に入る（タイトルは枠線に埋め込み） ----

func TestColumnsHaveTitleInBorder(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	lines := plain(m.View().Content)

	// ヘッダーの次の行が、4つの列の上の枠線
	top := lines[1]
	for _, want := range []string{"╭─ 未着手 (2) ─", "╭─ 処理中 (1) ─", "╭─ 処理済 (0) ─", "╭─ 完了 (1) ─"} {
		if !strings.Contains(top, want) {
			t.Errorf("%q が枠線にありません: %q", want, top)
		}
	}

	// 枠の中には、見出しの行も空行も無い（1行目からタスク）
	if !strings.Contains(lines[2], "A") || strings.Contains(lines[2], "未着手") {
		t.Errorf("枠の1行目からタスクが始まるはず: %q", lines[2])
	}
}

func TestSelectedColumnShowsPosition(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	count := func(m model, s string) int { return strings.Count(ansi.Strip(m.View().Content), s) }

	if count(m, "1 of 2") != 1 {
		t.Errorf("選択中の列の右下に位置が出るはず")
	}

	m, _ = press(m, keyDown)
	if count(m, "2 of 2") != 1 || count(m, "1 of 2") != 0 {
		t.Errorf("カーソルに追従するはず")
	}

	// 他の列を選ぶと、その列に移る。位置は選択中の列だけに出る
	m, _ = press(m, keyRight)
	out := ansi.Strip(m.View().Content)
	if strings.Count(out, " of ") != 1 || !strings.Contains(out, "1 of 1") {
		t.Errorf("選択中の列(1件)だけに出るはず:\n%s", out)
	}

	// 空の列には出さない
	m, _ = press(m, keyRight)
	if out := ansi.Strip(m.View().Content); strings.Contains(out, " of ") {
		t.Errorf("空の列には位置を出さないはず:\n%s", out)
	}
}

func TestScrollPositionInBorder(t *testing.T) {
	m, _ := newTimerTestModel(t, manyTasks(40))
	m.height = 24
	m.adjustScroll()

	for i := 0; i < 39; i++ {
		m, _ = press(m, keyDown)
	}
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "40 of 40") || !strings.Contains(out, "未着手 (40)") {
		t.Errorf("末尾の位置表示:\n%s", out)
	}
}

func TestDetailsAndTimerHaveTitles(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	lines := plain(m.View().Content)

	row, detailsCol := locate(t, lines, "╭─ Details ─")
	row2, timerCol := locate(t, lines, "╭─ Pomodoro ─")

	if row != row2 || timerCol <= detailsCol {
		t.Errorf("詳細とタイマーが同じ行に左右で並ぶはず: %d,%d / %d,%d", row, detailsCol, row2, timerCol)
	}
}

func TestVisibleRowsAccountsForFrame(t *testing.T) {
	m, _ := newTimerTestModel(t, nil)

	for _, h := range []int{15, 24, 40} {
		m.height = h
		if want := h - headerLines - detailsLines - footerLines - 2; m.visibleRows() != want {
			t.Errorf("高さ%d: got=%d, want=%d", h, m.visibleRows(), want)
		}
	}
}

// ---- 2. 背景を薄くする ----

func TestBackgroundIsDimmedBehindDialogs(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p")) // タイマーを動かして色を増やす

	const (
		gray      = "38;5;240"
		highlight = "48;2;211;211;211" // 選択行の背景
	)

	normal := m.View().Content
	if !strings.Contains(normal, highlight) {
		t.Fatalf("前提: 通常画面には選択行のハイライトがあるはず")
	}
	if strings.Contains(normal, gray) {
		t.Fatalf("前提: 通常画面は薄くしないはず")
	}

	dialogs := map[string]model{
		"add":      pressAll(m, char("a")),
		"edit":     pressAll(m, char("e")),
		"delete":   pressAll(m, char("d")),
		"settings": pressAll(m, char("t")),
	}

	for name, d := range dialogs {
		raw := d.View().Content
		lines := strings.Split(raw, "\n")

		// 背景のヘッダー行は灰色で、元の色や強調は残っていない
		if !strings.Contains(lines[0], gray) {
			t.Errorf("%s: 背景のヘッダーが薄くなっていません: %q", name, lines[0])
		}
		// 背景の選択行のハイライトが消えている（ポップアップ側にハイライトは無い）
		if strings.Contains(raw, highlight) {
			t.Errorf("%s: 背景のハイライトが残っています", name)
		}
		// 背景の文字は読める
		if out := ansi.Strip(raw); !strings.Contains(out, "未着手 (2)") || !strings.Contains(out, "RUNNING") {
			t.Errorf("%s: 背景の文字が消えています", name)
		}
	}

	// 閉じれば元に戻る
	closed := pressAll(dialogs["add"], keyEsc).View().Content
	if strings.Contains(closed, gray) || !strings.Contains(closed, highlight) {
		t.Errorf("閉じたあとは通常の色に戻るはず")
	}
}

func TestMenuHighlightIsNotDimmed(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keySpace)

	if raw := m.View().Content; !strings.Contains(raw, "48;2;211;211;211") {
		t.Errorf("メニューの選択行のハイライトは残るはず")
	}
}

// ---- 3. 削除確認のポップアップ ----

func TestDeletePopupContent(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("d"))

	if m.mode != modeConfirmDelete {
		t.Fatalf("確認モードになっていません")
	}

	lines := plain(m.View().Content)
	out := strings.Join(lines, "\n")

	for _, want := range []string{
		"╭─ Delete Task ─", "Delete this task?", `"A"`, "未着手 / Priority 高",
		"y Delete", "n/Esc Cancel",
		// 背景と、フォーム用でない下部のヘルプ
		"未着手 (2)", "╭─ Details ─", "y Delete  n/Esc Cancel",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	// 中央に置かれ、箱が欠けていない
	w, h := m.width, m.height
	bw := min(deleteMaxWidth, w-4)
	assertBoxAt(t, ansi.Strip(m.View().Content), (w-bw)/2, (h-deleteLines)/2, bw, deleteLines, "delete")
}

func TestDeletePopupKeys(t *testing.T) {
	// y だけが削除する。他のキーは全てキャンセル
	for _, cancel := range []tea.KeyPressMsg{char("n"), char("N"), keyEsc, keyEnter, keySpace, keyDown, char("x")} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("d"), cancel)

		if m.mode != modeNormal || len(m.tasks) != 4 {
			t.Errorf("%v: キャンセルされていません: mode=%v len=%d", cancel, m.mode, len(m.tasks))
		}
		if strings.Contains(ansi.Strip(m.View().Content), "Delete Task") {
			t.Errorf("%v: ポップアップが閉じていません", cancel)
		}
	}

	for _, yes := range []string{"y", "Y"} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("d"), char(yes))

		if m.mode != modeNormal || len(m.tasks) != 3 || taskByID(m, 1).ID != 0 {
			t.Errorf("%s: 削除されていません", yes)
		}
		if saved, err := loadTasks(m.path); err != nil || len(saved) != 3 {
			t.Errorf("%s: 保存されていません: %v %v", yes, saved, err)
		}
	}
}

func TestDeletePopupNotOpenedWithoutSelection(t *testing.T) {
	m, _ := newTimerTestModel(t, nil)
	m = pressAll(m, char("d"))

	if m.mode != modeNormal {
		t.Errorf("タスクが無いのに確認が開きました")
	}
}

func TestDeletePopupLongTitleStaysInsideBox(t *testing.T) {
	tasks := sampleTasks()
	tasks[0].Title = strings.Repeat("とても長い日本語のタイトル", 10)
	m, _ := newTimerTestModel(t, tasks)
	m = pressAll(m, char("d"))

	lines := plain(m.View().Content)
	row, _ := locate(t, lines, `"とても`)
	if !strings.Contains(lines[row], "…") || strings.Count(lines[row], "│") < 3 {
		t.Errorf("長いタイトルが枠の中に収まっていません: %q", lines[row])
	}
}

func TestDeletePopupHasRedBorder(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	if raw := pressAll(m, char("d")).View().Content; !strings.Contains(raw, "\x1b[31m╭─") {
		t.Errorf("削除ポップアップの枠が赤くありません")
	}
	// フォームはシアン
	if raw := pressAll(m, char("a")).View().Content; strings.Contains(raw, "\x1b[31m╭─ Add") || !strings.Contains(raw, "\x1b[36m╭─") {
		t.Errorf("フォームの枠がシアンではありません")
	}
}

// ---- 4. ステータス・重要度のメニュー ----

func TestMenuOpensWithSpaceOnChoiceFields(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	// Title では Space は空白の入力
	m, _ = press(m, keySpace)
	if m.selecting || m.formTask.Title != " " {
		t.Fatalf("Title の Space は空白入力のはず: selecting=%v title=%q", m.selecting, m.formTask.Title)
	}

	// Status
	m = pressAll(m, keyTab, keySpace)
	if !m.selecting {
		t.Fatalf("Status で Space を押してもメニューが開きません")
	}
	out := strings.Join(plain(m.View().Content), "\n")
	for _, want := range []string{"╭─ Status ─", "1 未着手", "2 処理中", "3 処理済", "4 完了"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q がありません:\n%s", want, out)
		}
	}

	// Priority
	m = pressAll(m, keyEsc, keyTab, keySpace)
	out = strings.Join(plain(m.View().Content), "\n")
	for _, want := range []string{"╭─ Priority ─", "1 高", "2 中", "3 低"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q がありません:\n%s", want, out)
		}
	}
	if strings.Contains(out, "4 ") && strings.Contains(out, "╭─ Priority") && strings.Contains(out, "4 完了") {
		t.Errorf("Priority のメニューに Status の選択肢が混ざっています")
	}

	// Due date では Space はカレンダー（メニューではなく、空白も入力しない）
	m = pressAll(m, keyEsc, keyTab, keySpace)
	if m.selecting || !m.picking || m.formTask.DueDate != "" {
		t.Errorf("Due date の Space はカレンダーを開くはず: selecting=%v picking=%v due=%q",
			m.selecting, m.picking, m.formTask.DueDate)
	}
}

func TestMenuNavigationAndChoose(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keySpace) // Status のメニュー（現在は 未着手）

	if m.selectCursor != 0 {
		t.Fatalf("現在の値が選ばれた状態で開くはず: %d", m.selectCursor)
	}

	m = pressAll(m, keyUp) // 上端で止まる
	if m.selectCursor != 0 {
		t.Fatalf("上端: %d", m.selectCursor)
	}
	m = pressAll(m, keyDown, keyDown)
	if m.selectCursor != 2 {
		t.Fatalf("下へ2つ: %d", m.selectCursor)
	}
	m = pressAll(m, char("j"), char("j"), char("j")) // 下端で止まる
	if m.selectCursor != 3 {
		t.Fatalf("下端: %d", m.selectCursor)
	}
	m = pressAll(m, char("k"))
	if m.selectCursor != 2 {
		t.Fatalf("k で上へ: %d", m.selectCursor)
	}

	// カーソル行がハイライトされる（選択だけでは値は変わらない）
	if m.formTask.Status != task.StatusTodo {
		t.Fatalf("確定前に値が変わっています")
	}

	m, _ = press(m, keyEnter)
	if m.selecting || m.formTask.Status != task.StatusProcessed {
		t.Fatalf("確定: selecting=%v status=%s", m.selecting, m.formTask.Status)
	}
	if m.mode != modeAdd || m.formField != fieldStatus {
		t.Fatalf("フォームは開いたまま、同じ項目にいるはず: mode=%v field=%v", m.mode, m.formField)
	}

	// 画面にも反映されている
	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "< 処理済 >") {
		t.Errorf("選んだ値がフォームに表示されていません")
	}
}

func TestMenuSpaceAlsoChooses(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keySpace, keyDown, keySpace)

	if m.selecting || m.formTask.Status != task.StatusInProgress {
		t.Fatalf("selecting=%v status=%s", m.selecting, m.formTask.Status)
	}
}

func TestMenuEscClosesOnlyTheMenu(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("x"), keyTab, keySpace, keyDown, keyEsc)

	if m.selecting || m.mode != modeAdd {
		t.Fatalf("Esc でメニューだけが閉じるはず: selecting=%v mode=%v", m.selecting, m.mode)
	}
	if m.formTask.Status != task.StatusTodo || m.formTask.Title != "x" {
		t.Fatalf("キャンセルしたので値は変わらないはず: %+v", m.formTask)
	}

	// もう一度 Esc でフォームが閉じる
	m, _ = press(m, keyEsc)
	if m.mode != modeNormal {
		t.Fatalf("2回目の Esc でフォームが閉じるはず")
	}
}

func TestMenuQuickNumberKeys(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keyTab, keySpace) // Priority のメニュー

	// 範囲外の数字・文字は無視
	m = pressAll(m, char("9"), char("0"), char("4"), char("x"))
	if !m.selecting || m.formTask.Priority != task.PriorityMedium {
		t.Fatalf("範囲外のキーで変わりました: selecting=%v priority=%s", m.selecting, m.formTask.Priority)
	}

	m = pressAll(m, char("3"))
	if m.selecting || m.formTask.Priority != task.PriorityLow {
		t.Fatalf("3 で低が選ばれるはず: selecting=%v priority=%s", m.selecting, m.formTask.Priority)
	}

	m = pressAll(m, keySpace, char("1"))
	if m.formTask.Priority != task.PriorityHigh {
		t.Fatalf("1 で高が選ばれるはず: %s", m.formTask.Priority)
	}
}

func TestMenuInitialCursorIsCurrentValue(t *testing.T) {
	tasks := sampleTasks()
	tasks[2].Priority = task.PriorityLow // C: 処理中 / 低
	m, _ := newTimerTestModel(t, tasks)
	m = pressAll(m, keyRight, char("e"), keyTab, keySpace)

	if m.selectCursor != 1 {
		t.Errorf("Status の初期位置: got=%d, want=1 (処理中)", m.selectCursor)
	}

	m = pressAll(m, keyEsc, keyTab, keySpace)
	if m.selectCursor != 2 {
		t.Errorf("Priority の初期位置: got=%d, want=2 (低)", m.selectCursor)
	}
}

// メニューを開いている間は、メニューだけがキーを受け取る
func TestMenuCapturesKeys(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("T"), keyTab, keySpace)

	before := m.formTask
	m = pressAll(m, keyTab, keyBackspace, keyCtrlU, char("x"), keyLeft, keyRight)

	if !m.selecting || m.formField != fieldStatus || m.formTask != before {
		t.Fatalf("メニュー中に他のキーが効きました: field=%v task=%+v", m.formField, m.formTask)
	}

	// 貼り付けも無視
	next, _ := m.Update(tea.PasteMsg{Content: "pasted"})
	if next.(model).formTask != before {
		t.Fatalf("メニュー中の貼り付けが効きました")
	}

	// Ctrl+C は常に効く
	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Fatalf("メニュー中も Ctrl+C で終了できるはず")
	}
	// q も効かない（メニュー中の文字キー）
	if _, cmd := press(m, char("q")); isQuit(cmd) {
		t.Fatalf("メニュー中の q で終了してしまいました")
	}
}

func TestMenuThenSave(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"))
	m = typeText(m, "メニューで追加")
	m = pressAll(m, keyTab, keySpace, char("3")) // 状態: 処理済
	m = pressAll(m, keyTab, keySpace, char("1")) // 重要度: 高
	m, _ = press(m, keyEnter)                    // 保存

	if m.mode != modeNormal {
		t.Fatalf("保存されていません: mode=%v errorMsg=%q", m.mode, m.errorMsg)
	}
	added := m.tasks[len(m.tasks)-1]
	if added.Title != "メニューで追加" || added.Status != task.StatusProcessed || added.Priority != task.PriorityHigh {
		t.Fatalf("追加されたタスク: %+v", added)
	}

	// Enter はメニューを開かず、これまでどおり保存する
	if sel, ok := m.selectedTask(); !ok || sel.ID != added.ID || m.column != 2 {
		t.Fatalf("追加したタスクが選択されていません: column=%d", m.column)
	}
}

func TestMenuLayout(t *testing.T) {
	for _, sz := range [][2]int{{80, 15}, {81, 16}, {80, 24}, {100, 30}, {120, 50}} {
		for _, field := range []formField{fieldStatus, fieldPriority} {
			m, _ := newTimerTestModel(t, sampleTasks())
			m.width, m.height = sz[0], sz[1]
			m = pressAll(m, char("a"))
			m = pressAll(m, tabs(int(field))...)
			m = pressAll(m, keySpace)

			if !m.selecting {
				t.Fatalf("メニューが開いていません")
			}

			ctx := "menu"
			content := ansi.Strip(m.View().Content)
			assertFits(t, m.View().Content, sz[0], sz[1], ctx)

			fx, fy, _, _ := formBox(sz[0], sz[1])
			row, n := 2, 4
			if field == fieldPriority {
				row, n = 3, 3
			}
			mx := min(fx+2+2+popupLabelW, sz[0]-menuWidth)
			my := min(fy+1+row, sz[1]-(n+2))

			assertBoxAt(t, content, mx, my, menuWidth, n+2, ctx)

			// 項目名は隠れず、フォームの枠の内側に収まる
			lines := strings.Split(content, "\n")
			label := "> Status"
			if field == fieldPriority {
				label = "> Priority"
			}
			if !strings.Contains(lines[my], label) {
				t.Errorf("%dx%d: 項目名が隠れています: %q", sz[0], sz[1], lines[my])
			}
			if my+n+2 > fy+popupLines-1 {
				t.Errorf("%dx%d: メニューがフォームの下端を超えています", sz[0], sz[1])
			}
		}
	}
}

func TestMenuHelpAndHint(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab)

	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "Space: pick from list") {
		t.Errorf("メニューを開く前はヒントが出るはず")
	}

	m = pressAll(m, keySpace)
	lines := plain(m.View().Content)
	out := strings.Join(lines, "\n")

	if last := lines[len(lines)-1]; !strings.Contains(last, "↑/↓ Select") || !strings.Contains(last, "Esc Back") {
		t.Errorf("メニュー用のヘルプが出ていません: %q", last)
	}
	// メニューに隠れて読めないヒントの断片が残らない
	for _, fragment := range []string{"Space:", "pick from", "cycle", "←/→:"} {
		if strings.Contains(out, fragment) {
			t.Errorf("ヒントの断片 %q が残っています:\n%s", fragment, out)
		}
	}
}

func TestTimerKeepsRunningWhileMenuOpen(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	m = pressAll(m, char("a"), keyTab, keySpace)

	c.advance(25 * time.Minute)
	m, _ = deliverTick(m)

	if !m.selecting || taskByID(m, 1).Pomodoros != 1 {
		t.Fatalf("メニュー中にタイマーが止まりました: selecting=%v", m.selecting)
	}
}

// ---- 5. タイマー設定のポップアップ ----

func TestSettingsPopupContent(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"))

	if m.mode != modeSettings {
		t.Fatalf("設定画面が開きません")
	}

	lines := plain(m.View().Content)
	out := strings.Join(lines, "\n")

	for _, want := range []string{
		"╭─ Settings ─", "> Focus       25m", "Short break 5m", "Long break  15m", "Cycles      4", "Auto-start  Off", "Auto-move   Off",
		"e.g. 25 (minutes), 25m, 90s, 1h30m",
		"Enter Save", "未着手 (2)", // 背景とヘルプ
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	x, y, w, h := settingsBox(m.width, m.height)
	assertBoxAt(t, ansi.Strip(m.View().Content), x, y, w, h, "settings")
}

func TestSettingsFieldNavigationAndHints(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"))

	wants := []string{"e.g. 25 (minutes)", "e.g. 25 (minutes)", "e.g. 25 (minutes)", "before a long break (1-12)", "automatically", "Move a 未着手 task to 処理中", "Highlight tasks due within N days (0-30)"}
	for i, want := range wants {
		if m.settings.field != settingsField(i) {
			t.Fatalf("項目%d: field=%v", i, m.settings.field)
		}
		if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, want) {
			t.Errorf("項目%d のヒント %q がありません", i, want)
		}
		m, _ = press(m, keyTab)
	}

	// 一周して戻る
	if m.settings.field != setFocus {
		t.Fatalf("Tab で一周するはず: %v", m.settings.field)
	}
	m = pressAll(m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.settings.field != setSoon {
		t.Fatalf("Shift+Tab で逆順: %v", m.settings.field)
	}
	m = pressAll(m, keyUp, keyUp, keyDown)
	if m.settings.field != setMove {
		t.Fatalf("↑↓ でも移動できるはず: %v", m.settings.field)
	}
}

func TestSettingsEditAndSave(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "50")
	m = pressAll(m, keyTab, keyCtrlU)
	m = typeText(m, "7")
	m = pressAll(m, keyTab, keyCtrlU)
	m = typeText(m, "20m")
	m = pressAll(m, keyTab, keyCtrlU)
	m = typeText(m, "3")
	m = pressAll(m, keyTab, keyRight) // 自動開始 On
	m, _ = press(m, keyEnter)

	want := pomoConfig{focus: 50 * time.Minute, shortBreak: 7 * time.Minute, longBreak: 20 * time.Minute, cycles: 3, auto: true,
		dueSoonDays: 3, sort: task.SortManual}
	if m.mode != modeNormal || m.pomo.cfg != want {
		t.Fatalf("mode=%v cfg=%+v errorMsg=%q", m.mode, m.pomo.cfg, m.errorMsg)
	}
	if m.pomo.timeLeft() != 50*time.Minute {
		t.Fatalf("開始前なので、すぐ新しい長さになるはず: %v", m.pomo.timeLeft())
	}
	if m.notice != "Timer settings saved." {
		t.Fatalf("notice=%q", m.notice)
	}

	// 画面にも反映（サイクル数・次の休憩・残り時間）
	out := strings.Join(plain(m.View().Content), "\n")
	for _, w := range []string{"50:00", "[ ][ ][ ]  Next: Short 7m", "Timer settings saved."} {
		if !strings.Contains(out, w) {
			t.Errorf("%q が画面にありません:\n%s", w, out)
		}
	}
	if strings.Contains(out, "[ ][ ][ ][ ]") {
		t.Errorf("サイクル数が古いままです")
	}

	// 開き直すと、保存した値が入っている
	m = pressAll(m, char("t"))
	if got, _, err := m.settings.toConfig(); err != nil || got != want {
		t.Fatalf("開き直した値: %+v err=%v", got, err)
	}
}

func TestSettingsDoNotAffectRunningPhase(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	c.advance(5 * time.Minute) // 残り 20:00

	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "50")
	m = pressAll(m, keyTab, keyCtrlU)
	m = typeText(m, "10")
	m, _ = press(m, keyEnter)

	if m.pomo.timeLeft() != 20*time.Minute || m.pomo.state != pomoRunning {
		t.Fatalf("実行中の分は変わらないはず: left=%v state=%v", m.pomo.timeLeft(), m.pomo.state)
	}
	if !strings.Contains(m.notice, "current phase keeps its length") {
		t.Fatalf("notice=%q", m.notice)
	}

	// 次のフェーズから新しい長さ
	m, _ = finishPhase(m, c)
	if m.pomo.phase != phaseShortBreak || m.pomo.remaining != 10*time.Minute {
		t.Fatalf("休憩は新しい長さ: phase=%v remaining=%v", m.pomo.phase, m.pomo.remaining)
	}
	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c)
	if m.pomo.phase != phaseFocus || m.pomo.remaining != 50*time.Minute {
		t.Fatalf("次の集中は新しい長さ: phase=%v remaining=%v", m.pomo.phase, m.pomo.remaining)
	}
}

func TestSettingsValidationErrors(t *testing.T) {
	cases := []struct {
		name  string
		field settingsField
		value string
		want  string
	}{
		{"集中が空", setFocus, "", "Focus: required"},
		{"集中が文字", setFocus, "abc", "Focus: enter minutes (25) or 25m / 90s / 1h30m"},
		{"集中がゼロ", setFocus, "0", "Focus: must be greater than zero"},
		{"集中が負", setFocus, "-5", "Focus: must be greater than zero"},
		{"短い休憩が長すぎ", setShort, "25h", "Short break: must be at most 24h"},
		{"長い休憩が不正", setLong, "1x", "Long break: enter minutes (25) or 25m / 90s / 1h30m"},
		{"サイクルがゼロ", setCycles, "0", "Cycles: must be between 1 and 12"},
		{"サイクルが多すぎ", setCycles, "13", "Cycles: must be between 1 and 12"},
		{"サイクルが小数", setCycles, "2.5", "Cycles: must be a whole number"},
	}

	for _, tc := range cases {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("t"))
		m.settings.values[tc.field] = tc.value
		m.settings.field = setAuto // 別の項目にいても、誤った項目へ移動するはず
		before := m.pomo.cfg

		m, _ = press(m, keyEnter)

		if m.mode != modeSettings || m.pomo.cfg != before {
			t.Errorf("%s: 誤りなのに確定されました: mode=%v", tc.name, m.mode)
			continue
		}
		if m.errorMsg != tc.want {
			t.Errorf("%s: errorMsg=%q, want=%q", tc.name, m.errorMsg, tc.want)
		}
		if m.settings.field != tc.field {
			t.Errorf("%s: 誤った項目に移動していません: %v", tc.name, m.settings.field)
		}

		// エラーはポップアップ内に1回だけ出て、次のキー入力で消える
		lines := plain(m.View().Content)
		if got := countOf(lines, tc.want); got != 1 {
			t.Errorf("%s: エラーの表示回数=%d", tc.name, got)
		}
		row, _ := locate(t, lines, "! "+tc.want)
		if strings.Count(lines[row], "│") < 3 {
			t.Errorf("%s: エラーがポップアップの外に出ています", tc.name)
		}
		m = pressAll(m, keyBackspace)
		if m.errorMsg != "" {
			t.Errorf("%s: エラーが消えていません", tc.name)
		}
	}
}

func TestSettingsFixErrorAndSave(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "abc")
	m, _ = press(m, keyEnter)
	if m.mode != modeSettings {
		t.Fatal("エラーで閉じてしまいました")
	}

	m = pressAll(m, keyCtrlU)
	m = typeText(m, "45")
	m, _ = press(m, keyEnter)

	if m.mode != modeNormal || m.pomo.cfg.focus != 45*time.Minute {
		t.Fatalf("直して保存できるはず: mode=%v cfg=%+v", m.mode, m.pomo.cfg)
	}
}

func TestSettingsCancelDiscards(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m.settingsPath = filepath.Join(t.TempDir(), "settings.json")
	before := m.pomo.cfg

	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "99")
	m = pressAll(m, keyEsc)

	if m.mode != modeNormal || m.pomo.cfg != before {
		t.Fatalf("キャンセルで変わりました: %+v", m.pomo.cfg)
	}
	if _, err := os.Stat(m.settingsPath); err == nil {
		t.Fatal("キャンセルしたのに保存されました")
	}

	// 開き直すと、入力途中の値ではなく現在の設定が入っている
	m = pressAll(m, char("t"))
	if m.settings.values[setFocus] != "25m" {
		t.Fatalf("開き直した値: %q", m.settings.values[setFocus])
	}
}

func TestSettingsInputIsText(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"), keyCtrlU)

	// タイマー操作・終了のキーは、設定画面では文字として入力される
	m, cmd := press(m, char("q"))
	if isQuit(cmd) {
		t.Fatal("設定画面の q で終了してしまいました")
	}
	m = pressAll(m, char("p"), char("x"), char("s"), char("t"))

	if m.settings.values[setFocus] != "qpxst" || m.pomo.state != pomoIdle || m.mode != modeSettings {
		t.Fatalf("value=%q state=%v mode=%v", m.settings.values[setFocus], m.pomo.state, m.mode)
	}

	// 空白は入力できない（Space は無視）
	m = pressAll(m, keySpace)
	if m.settings.values[setFocus] != "qpxst" {
		t.Fatalf("空白が入力されました: %q", m.settings.values[setFocus])
	}

	// Ctrl+C は常に効く
	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Fatal("設定画面でも Ctrl+C で終了できるはず")
	}
}

func TestSettingsInputEditing(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"), keyCtrlU)

	m = typeText(m, "123")
	m = pressAll(m, keyBackspace)
	if m.settings.values[setFocus] != "12" {
		t.Fatalf("Backspace: %q", m.settings.values[setFocus])
	}
	m = pressAll(m, keyCtrlU, keyBackspace) // 空でもパニックしない
	if m.settings.values[setFocus] != "" {
		t.Fatalf("Ctrl+U: %q", m.settings.values[setFocus])
	}

	// 長さの上限
	m = typeText(m, strings.Repeat("9", 30))
	if got := len(m.settings.values[setFocus]); got != maxSettingsInput {
		t.Fatalf("文字数の上限: %d", got)
	}

	// 貼り付けは空白を取り除く。自動開始の項目では無視
	m = pressAll(m, keyCtrlU)
	next, _ := m.Update(tea.PasteMsg{Content: " 1 h\n3 0m "})
	m = next.(model)
	if m.settings.values[setFocus] != "1h30m" {
		t.Fatalf("貼り付け: %q", m.settings.values[setFocus])
	}
	m = pressAll(m, tabs(4)...)
	next, _ = m.Update(tea.PasteMsg{Content: "zzz"})
	m = next.(model)
	if m.settings.auto || m.settings.values[setFocus] != "1h30m" || m.settings.values[setCycles] != "4" {
		t.Fatalf("自動開始の項目への貼り付けが効きました: %+v", m.settings)
	}
}

func TestSettingsAutoToggle(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"))
	m = pressAll(m, tabs(4)...)

	for i, key := range []tea.KeyPressMsg{keyRight, keyLeft, keySpace} {
		m = pressAll(m, key)
		if want := i%2 == 0; m.settings.auto != want {
			t.Fatalf("%d回目: auto=%v, want=%v", i, m.settings.auto, want)
		}
	}

	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "< On >") {
		t.Errorf("選択中の自動開始は < On > と表示されるはず")
	}

	// 自動移動も同じように切り替わる（テスト用モデルでは最初 Off）
	m = pressAll(m, keyTab)
	if m.settings.field != setMove || m.settings.move {
		t.Fatalf("前提: field=%v move=%v", m.settings.field, m.settings.move)
	}
	for i, key := range []tea.KeyPressMsg{keyRight, keyLeft, keySpace} {
		m = pressAll(m, key)
		if want := i%2 == 0; m.settings.move != want {
			t.Fatalf("自動移動 %d回目: move=%v, want=%v", i, m.settings.move, want)
		}
	}
	if m.settings.auto != true {
		t.Fatalf("自動移動の切り替えが自動開始に影響しました")
	}

	// 文字入力項目（期限が近い日数・集中）では ←/→ は何もしない
	m = pressAll(m, keyTab, keyRight, keyLeft)
	if m.settings.field != setSoon || m.settings.soon != "3" {
		t.Errorf("期限が近い日数の項目で ←/→ が効きました: field=%v soon=%q", m.settings.field, m.settings.soon)
	}
	m = pressAll(m, keyTab, keyRight, keyLeft)
	if m.settings.field != setFocus || m.settings.values[setFocus] != "25m" {
		t.Errorf("文字入力項目で ←/→ が効きました")
	}
}

func TestSettingsPersist(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m.settingsPath = filepath.Join(t.TempDir(), "cfg", "settings.json")

	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "40")
	m, _ = press(m, keyEnter)

	got, err := loadPomoConfig(m.settingsPath, defaultPomoConfig())
	if err != nil || got != m.pomo.cfg || got.focus != 40*time.Minute {
		t.Fatalf("保存された設定: %+v err=%v", got, err)
	}
	if m.errorMsg != "" {
		t.Fatalf("errorMsg=%q", m.errorMsg)
	}
}

func TestSettingsSaveFailureStillApplies(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	// 保存先の親が通常ファイルなので、ディレクトリを作れず保存に失敗する
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.settingsPath = filepath.Join(blocker, "settings.json")

	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "40")
	m, _ = press(m, keyEnter)

	if m.pomo.cfg.focus != 40*time.Minute || m.mode != modeNormal {
		t.Fatalf("保存に失敗しても、この起動中は適用されるはず")
	}
	if !strings.HasPrefix(m.errorMsg, "Failed to save settings: ") {
		t.Fatalf("errorMsg=%q", m.errorMsg)
	}
	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "Failed to save settings") {
		t.Fatalf("エラーが画面に出ていません")
	}
}

func TestSettingsWithoutPathDoesNotSave(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks()) // settingsPath は空
	m = pressAll(m, char("t"), keyCtrlU)
	m = typeText(m, "40")
	m, _ = press(m, keyEnter)

	if m.errorMsg != "" || m.pomo.cfg.focus != 40*time.Minute {
		t.Fatalf("errorMsg=%q", m.errorMsg)
	}
}

func TestTimerRunsWhileSettingsOpen(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	m = pressAll(m, char("t"))

	c.advance(25 * time.Minute)
	m, _ = deliverTick(m)

	if m.mode != modeSettings || taskByID(m, 1).Pomodoros != 1 {
		t.Fatalf("設定中にタイマーが止まりました: mode=%v", m.mode)
	}
}

func TestSettingsKeyIsTextInsideForm(t *testing.T) {
	// t キーは通常画面だけで設定を開く。フォーム内では文字入力
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("t"))
	if m.mode != modeAdd || m.formTask.Title != "t" {
		t.Fatalf("フォーム内の t は文字入力のはず: mode=%v", m.mode)
	}
}

// ---- どのダイアログ・端末サイズでもはみ出さない ----

func TestAllDialogsFitTerminal(t *testing.T) {
	sizes := [][2]int{{80, 15}, {81, 16}, {80, 24}, {100, 30}, {120, 50}, {200, 60}}

	for _, sz := range sizes {
		base, c := newTimerTestModel(t, manyTasks(30))
		base.width, base.height = sz[0], sz[1]
		base.tasks[0].Title = strings.Repeat("とても長い日本語のタイトル", 8)
		base.tasks[0].Memo = strings.Repeat("メモ", 60)
		base.pomo.cfg.cycles = 12

		running, _ := press(base, char("p"))
		c.advance(7*time.Minute + 3*time.Second)

		views := map[string]model{
			"board":    running,
			"add":      pressAll(running, char("a"), char("x")),
			"edit":     pressAll(running, char("e")),
			"menu":     pressAll(running, char("e"), keyTab, keySpace),
			"priority": pressAll(running, char("e"), keyTab, keyTab, keySpace),
			"delete":   pressAll(running, char("d")),
			"settings": pressAll(running, char("t")),
		}

		bad := pressAll(running, char("t"), keyCtrlU)
		bad = typeText(bad, strings.Repeat("x", 12))
		bad, _ = press(bad, keyEnter)
		views["settingsError"] = bad

		long := pressAll(running, char("a"))
		long = typeText(long, strings.Repeat("あ", 80))
		views["longInput"] = long

		for name, m := range views {
			assertFits(t, m.View().Content, sz[0], sz[1], name)

			if got := len(strings.Split(m.View().Content, "\n")); got != sz[1] {
				t.Errorf("%dx%d %s: 画面の高さを使い切っていません: %d", sz[0], sz[1], name, got)
			}
		}

		// ダイアログの箱が欠けていない
		plainOf := func(m model) string { return ansi.Strip(m.View().Content) }

		x, y, w, h := formBox(sz[0], sz[1])
		assertBoxAt(t, plainOf(views["add"]), x, y, w, h, "add")

		sx, sy, sw, sh := settingsBox(sz[0], sz[1])
		assertBoxAt(t, plainOf(views["settings"]), sx, sy, sw, sh, "settings")
		assertBoxAt(t, plainOf(views["settingsError"]), sx, sy, sw, sh, "settingsError")

		dw := min(deleteMaxWidth, sz[0]-4)
		assertBoxAt(t, plainOf(views["delete"]), (sz[0]-dw)/2, (sz[1]-deleteLines)/2, dw, deleteLines, "delete")
	}
}

// どの項目のどのエラーも、ポップアップの幅に収まって途中で切れない
func TestSettingsErrorsFitInPopup(t *testing.T) {
	inner := popupMaxWidth - 4 // ポップアップの内側の幅

	bad := map[settingsField][]string{
		setFocus:  {"", "abc", "0", "-5", "25h", "inf", "NaN", "0.001"},
		setShort:  {"", "abc", "0", "-5", "25h", "inf", "NaN", "0.001"},
		setLong:   {"", "abc", "0", "-5", "25h", "inf", "NaN", "0.001"},
		setCycles: {"", "abc", "0", "13", "2.5", "-1"},
		setSoon:   {"", "abc", "-1", "31", "2.5"},
	}

	for field, values := range bad {
		for _, v := range values {
			form := newSettingsForm(defaultPomoConfig())
			*form.text(field) = v

			_, _, err := form.toConfig()
			if err == nil {
				t.Errorf("%v=%q: エラーを期待しました", field, v)
				continue
			}
			if w := ansi.StringWidth("! " + err.Error()); w > inner {
				t.Errorf("%v=%q: エラーが長すぎて切れます (%d > %d): %s", field, v, w, inner, err)
			}
		}
	}
}
