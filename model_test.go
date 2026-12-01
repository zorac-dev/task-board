package main

import (
	"learning-go/task"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ---- テスト用ヘルパー ----

func newTestModel(t *testing.T, tasks []task.Task) model {
	t.Helper()
	m, _ := newTimerTestModel(t, tasks)
	return m
}

// 手動で進められる時計
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// ポモドーロの時計を差し替えたモデル（25分待たずにテストできる）
func newTimerTestModel(t *testing.T, tasks []task.Task) (model, *fakeClock) {
	t.Helper()

	clock := &fakeClock{t: time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)}

	m := model{
		tasks:  tasks,
		path:   filepath.Join(t.TempDir(), "tasks.json"), // 実際の tasks.json は触らない
		nextID: task.NextID(tasks),
		width:  100,
		height: 30,
		pomo:   newPomodoro(defaultPomoConfig()),

		dueSoon: defaultPomoConfig().dueSoonDays,
		sortKey: task.SortManual,
		stored:  defaultPomoConfig(),
	}
	m.pomo.now = clock.now

	// 既存のテストは「p を押してもタスクの列は動かない」ことを前提にしているので、
	// 自動移動は切っておく（自動移動のテストでは明示的に有効にする）
	m.pomo.cfg.moveOnStart = false

	return m, clock
}

// キー入力を1回送る
func press(m model, key tea.KeyPressMsg) (model, tea.Cmd) {
	next, cmd := m.Update(key)
	return next.(model), cmd
}

func char(s string) tea.KeyPressMsg {
	r := []rune(s)
	return tea.KeyPressMsg{Code: r[0], Text: s}
}

var (
	keyEnter     = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyTab       = tea.KeyPressMsg{Code: tea.KeyTab}
	keyBackspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keySpace     = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyLeft      = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyRight     = tea.KeyPressMsg{Code: tea.KeyRight}
	keyUp        = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown      = tea.KeyPressMsg{Code: tea.KeyDown}
	keyCtrlC     = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyCtrlU     = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
)

// 複数キーを順に送る
func pressAll(m model, keys ...tea.KeyPressMsg) model {
	for _, k := range keys {
		m, _ = press(m, k)
	}
	return m
}

func sampleTasks() []task.Task {
	return []task.Task{
		{ID: 1, Title: "A", Status: task.StatusTodo, Priority: task.PriorityHigh},
		{ID: 2, Title: "B", Status: task.StatusTodo, Priority: task.PriorityMedium},
		{ID: 3, Title: "C", Status: task.StatusInProgress, Priority: task.PriorityLow},
		{ID: 4, Title: "D", Status: task.StatusCompleted, Priority: task.PriorityMedium},
	}
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// ---- 追加 ----

func TestAddTask(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	// a → タイトル入力 → Tab で重要度まで移動 → 右で「低」 → Enter
	m = pressAll(m, char("a"))
	if m.mode != modeAdd {
		t.Fatalf("追加モードになっていません: %v", m.mode)
	}
	m = pressAll(m, char("牛"), char("乳"), keySpace, char("x")) // 日本語・空白も入力できる
	m = pressAll(m, keyTab, keyTab, keyRight)
	m, _ = press(m, keyEnter)

	if m.mode != modeNormal {
		t.Fatalf("通常モードに戻っていません: %v", m.mode)
	}
	if len(m.tasks) != 5 {
		t.Fatalf("タスク数: got=%d, want=5", len(m.tasks))
	}

	added := m.tasks[4]
	if added.ID != 5 || added.Title != "牛乳 x" || added.Priority != task.PriorityLow || added.Status != task.StatusTodo {
		t.Fatalf("追加されたタスクが想定と違います: %+v", added)
	}

	// 追加したタスクが選択されている
	if sel, ok := m.selectedTask(); !ok || sel.ID != 5 {
		t.Fatalf("追加したタスクが選択されていません: %+v", sel)
	}

	// ファイルに保存されている
	saved, err := loadTasks(m.path)
	if err != nil || len(saved) != 5 {
		t.Fatalf("保存内容が想定と違います: len=%d, err=%v", len(saved), err)
	}
}

func TestAddTaskUsesCurrentColumnStatus(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, keyRight, char("a")) // 「処理中」列で追加

	if m.formTask.Status != task.StatusInProgress {
		t.Fatalf("初期ステータス: got=%s", m.formTask.Status)
	}
}

func TestAddTaskRequiresTitle(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keySpace, keySpace) // 空白だけ
	m, _ = press(m, keyEnter)

	if m.mode != modeAdd || len(m.tasks) != 4 {
		t.Fatalf("空タイトルで確定できてしまいました: mode=%v, len=%d", m.mode, len(m.tasks))
	}
	if m.errorMsg == "" {
		t.Fatal("エラーメッセージが表示されていません")
	}
}

func TestAddTaskInvalidDueDate(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("x"))
	m = pressAll(m, keyTab, keyTab, keyTab) // Due Date へ
	m = pressAll(m, char("2"), char("0"), char("2"), char("6"), char("/"), char("1"))
	m, _ = press(m, keyEnter)

	if m.mode != modeAdd || len(m.tasks) != 4 {
		t.Fatalf("不正な日付で確定できてしまいました")
	}
	if m.formField != fieldDueDate || m.errorMsg == "" {
		t.Fatalf("期限日の項目にエラーが表示されるべきです: field=%v, msg=%q", m.formField, m.errorMsg)
	}
}

func TestFormCancel(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("x"), keyEsc)

	if m.mode != modeNormal || len(m.tasks) != 4 {
		t.Fatalf("キャンセルできていません")
	}
	if _, err := os.Stat(m.path); err == nil {
		t.Fatal("キャンセルしたのにファイルが保存されています")
	}
}

func TestFormTypingQDoesNotQuit(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m, cmd := press(pressAll(m, char("a")), char("q"))

	if isQuit(cmd) || m.formTask.Title != "q" {
		t.Fatalf("フォーム内の q は文字入力のはずです: title=%q", m.formTask.Title)
	}
}

func TestCtrlCQuitsInAnyMode(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Error("通常モードで Ctrl+C が効きません")
	}
	if _, cmd := press(pressAll(m, char("a")), keyCtrlC); !isQuit(cmd) {
		t.Error("追加フォームで Ctrl+C が効きません")
	}
	if _, cmd := press(pressAll(m, char("d")), keyCtrlC); !isQuit(cmd) {
		t.Error("削除確認で Ctrl+C が効きません")
	}
	if _, cmd := press(m, char("q")); !isQuit(cmd) {
		t.Error("q で終了しません")
	}
}

func TestBackspaceAndClear(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("あ"), char("い"), char("う"), keyBackspace)
	if m.formTask.Title != "あい" {
		t.Fatalf("全角1文字ずつ消えるべきです: %q", m.formTask.Title)
	}
	m = pressAll(m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.formTask.Title != "" {
		t.Fatalf("Ctrl+U で全消去されるべきです: %q", m.formTask.Title)
	}
	// 空でも Backspace でパニックしない
	_ = pressAll(m, keyBackspace)
}

func TestPaste(t *testing.T) {
	m := pressAll(newTestModel(t, sampleTasks()), char("a"))
	next, _ := m.Update(tea.PasteMsg{Content: "line1\nline2"})
	m = next.(model)

	if m.formTask.Title != "line1 line2" {
		t.Fatalf("貼り付け結果: %q", m.formTask.Title)
	}
}

// ---- 編集 ----

func TestEditTaskFollowsToNewColumn(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	// 未着手の先頭(ID=1)を編集 → タイトル変更 → ステータスを「処理中」へ
	m = pressAll(m, char("e"))
	if m.mode != modeEdit || m.formTask.ID != 1 {
		t.Fatalf("編集モードになっていません")
	}
	m = pressAll(m, char("!"))
	m = pressAll(m, keyTab, keyRight)
	m, _ = press(m, keyEnter)

	if m.tasks[0].Title != "A!" || m.tasks[0].Status != task.StatusInProgress {
		t.Fatalf("更新内容が想定と違います: %+v", m.tasks[0])
	}
	// 選択が移動先の列で同じタスクを指している
	if sel, ok := m.selectedTask(); !ok || sel.ID != 1 || m.column != 1 {
		t.Fatalf("選択が追従していません: column=%d, selected=%+v", m.column, sel)
	}
}

func TestEditWithNoTaskDoesNothing(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m = pressAll(m, keyRight, keyRight, char("e")) // 「処理済」列は空

	if m.mode != modeNormal {
		t.Fatalf("タスクが無い列で編集モードに入りました")
	}
}

// ---- 削除 ----

func TestDeleteWithConfirmation(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	// n でキャンセル
	m = pressAll(m, char("d"))
	if m.mode != modeConfirmDelete {
		t.Fatalf("確認モードになっていません")
	}
	m = pressAll(m, char("n"))
	if m.mode != modeNormal || len(m.tasks) != 4 {
		t.Fatalf("キャンセルできていません")
	}

	// 2件目(B)を y で削除 → 末尾なのでカーソルが前に戻る
	m = pressAll(m, keyDown, char("d"), char("y"))
	if len(m.tasks) != 3 {
		t.Fatalf("削除されていません: %d", len(m.tasks))
	}
	if m.cursor != 0 {
		t.Fatalf("カーソル位置が調整されていません: %d", m.cursor)
	}
	if sel, _ := m.selectedTask(); sel.ID != 1 {
		t.Fatalf("選択が想定と違います: %+v", sel)
	}

	saved, _ := loadTasks(m.path)
	if len(saved) != 3 {
		t.Fatalf("削除が保存されていません: %d", len(saved))
	}
}

// ---- ステータス移動 ----

func TestShiftMoveDoesNotWrap(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	// 先頭列で H → 何も起きない
	m, _ = press(m, char("H"))
	if m.tasks[0].Status != task.StatusTodo {
		t.Fatalf("先頭列で戻れてしまいました")
	}

	// L で右へ、H で戻る
	m, _ = press(m, char("L"))
	if m.tasks[0].Status != task.StatusInProgress || m.column != 1 {
		t.Fatalf("L で移動していません")
	}
	m, _ = press(m, char("H"))
	if m.tasks[0].Status != task.StatusTodo || m.column != 0 {
		t.Fatalf("H で戻っていません")
	}

	// 完了のタスクは L で動かない
	m = newTestModel(t, sampleTasks())
	m = pressAll(m, keyRight, keyRight, keyRight, char("L"))
	if m.tasks[3].Status != task.StatusCompleted {
		t.Fatalf("最後の列で進めてしまいました")
	}
}

func TestNavigationBounds(t *testing.T) {
	m := newTestModel(t, sampleTasks())

	m = pressAll(m, keyLeft, keyUp) // 左端・上端で何も起きない
	if m.column != 0 || m.cursor != 0 {
		t.Fatalf("column=%d cursor=%d", m.column, m.cursor)
	}

	m = pressAll(m, keyDown, keyDown, keyDown) // 2件しか無い
	if m.cursor != 1 {
		t.Fatalf("下端で止まるべきです: %d", m.cursor)
	}

	// 列を移動しても行位置は範囲内に収まる
	m = pressAll(m, keyRight) // 処理中は1件
	if m.column != 1 || m.cursor != 0 {
		t.Fatalf("column=%d cursor=%d", m.column, m.cursor)
	}

	m = pressAll(m, keyRight, keyRight, keyRight) // 右端を超えない
	if m.column != 3 {
		t.Fatalf("column=%d", m.column)
	}
}

// ---- スクロール ----

func manyTasks(n int) []task.Task {
	var tasks []task.Task
	for i := 1; i <= n; i++ {
		tasks = append(tasks, task.Task{
			ID: i, Title: "task" + strconv.Itoa(i),
			Status: task.StatusTodo, Priority: task.PriorityMedium,
		})
	}
	return tasks
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	m := newTestModel(t, manyTasks(40))
	m.height = 24
	m.adjustScroll()

	rows := m.visibleRows()
	if rows >= 40 || rows < 1 {
		t.Fatalf("想定外の表示行数: %d", rows)
	}

	for i := 0; i < 39; i++ {
		m, _ = press(m, keyDown)
		if m.cursor < m.scroll || m.cursor >= m.scroll+rows {
			t.Fatalf("カーソルが画面外です: cursor=%d scroll=%d rows=%d", m.cursor, m.scroll, rows)
		}
	}
	if m.cursor != 39 || m.scroll != 40-rows {
		t.Fatalf("末尾: cursor=%d scroll=%d", m.cursor, m.scroll)
	}

	// 選択中のタスクが実際に描画されている
	out := ansi.Strip(m.View().Content)
	if !strings.Contains(out, "task40") {
		t.Fatalf("末尾のタスクが描画されていません:\n%s", out)
	}
	if strings.Contains(out, "task1 ") {
		t.Fatalf("画面外のはずの先頭が描画されています")
	}
	if !strings.Contains(out, "(40)") {
		t.Fatalf("列見出しの件数は全件数のはずです")
	}

	// 上に戻る
	for i := 0; i < 39; i++ {
		m, _ = press(m, keyUp)
	}
	if m.cursor != 0 || m.scroll != 0 {
		t.Fatalf("先頭: cursor=%d scroll=%d", m.cursor, m.scroll)
	}
}

// ---- 描画 ----

func TestViewFitsTerminal(t *testing.T) {
	tasks := manyTasks(30)
	tasks[0].Title = "とても長い日本語のタイトルでも列からはみ出さないことを確認する"
	tasks[0].DueDate = "2020-01-01" // 期限切れ
	tasks[1].Status = task.StatusCompleted
	tasks[2].Status = task.StatusInProgress

	sizes := [][2]int{{80, 15}, {80, 24}, {100, 30}, {120, 50}, {200, 60}, {81, 16}, {77, 31}}

	for _, sz := range sizes {
		m := newTestModel(t, tasks)
		m.width, m.height = sz[0], sz[1]
		m.adjustScroll()

		modes := map[string]model{"board": m}

		add := m
		add.mode = modeAdd
		add.formTask = task.Task{Title: strings.Repeat("あ", 80), Status: task.StatusTodo, Priority: task.PriorityHigh}
		modes["add"] = add

		del := m
		del.mode = modeConfirmDelete
		modes["confirm"] = del

		errm := m
		errm.errorMsg = "Failed to save tasks: " + strings.Repeat("x", 200)
		modes["error"] = errm

		for name, mm := range modes {
			lines := strings.Split(mm.View().Content, "\n")
			if len(lines) > sz[1] {
				t.Errorf("%dx%d %s: 行数が端末の高さを超えています: %d", sz[0], sz[1], name, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > sz[0] {
					t.Errorf("%dx%d %s: %d行目が端末の幅を超えています: %d", sz[0], sz[1], name, i+1, w)
				}
			}
		}
	}
}

func TestViewBoardUsesFullHeight(t *testing.T) {
	m := newTestModel(t, manyTasks(40))
	m.width, m.height = 100, 30
	m.adjustScroll()

	if got := len(strings.Split(m.View().Content, "\n")); got != 30 {
		t.Fatalf("画面の高さを使い切るべきです: got=%d, want=30", got)
	}
}

func TestViewSmallTerminal(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m.width, m.height = 40, 10

	if out := m.View().Content; !strings.Contains(out, "too small") {
		t.Fatalf("小さすぎる端末向けのメッセージが出ていません: %q", out)
	}
}

func TestViewBeforeFirstResize(t *testing.T) {
	m := newTestModel(t, sampleTasks())
	m.width, m.height = 0, 0
	_ = m.View() // パニックしないこと
}

func TestViewUsesAltScreen(t *testing.T) {
	if !newTestModel(t, nil).View().AltScreen {
		t.Fatal("AltScreen が有効になっていません")
	}
}

func TestViewEmptyBoard(t *testing.T) {
	m := newTestModel(t, nil)
	out := ansi.Strip(m.View().Content)

	for _, s := range statuses {
		if !strings.Contains(out, string(s)+" (0)") {
			t.Errorf("%s の列が表示されていません", s)
		}
	}
	if !strings.Contains(out, "No task selected") {
		t.Errorf("空のときの詳細表示がありません")
	}

	// 空の状態で全操作してもパニックしない
	m = pressAll(m, keyDown, keyUp, keySpace, char("e"), char("d"), char("H"), char("L"), keyLeft, keyRight)
}

func TestSelectedRowIsHighlightedAndOverdueMarked(t *testing.T) {
	tasks := sampleTasks()
	tasks[0].DueDate = "2020-01-01"
	m := newTestModel(t, tasks)

	out := ansi.Strip(m.View().Content)
	if !strings.Contains(out, "! A") {
		t.Errorf("期限切れの印(!)が出ていません:\n%s", out)
	}
	if !strings.Contains(out, "日超過)") {
		t.Errorf("詳細に「N日超過」が出ていません")
	}
	if !strings.Contains(out, "1 overdue") {
		t.Errorf("ヘッダーに期限切れ件数が出ていません")
	}
}
