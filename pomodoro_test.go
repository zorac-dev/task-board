package main

import (
	"encoding/json"
	"learning-go/task"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// 現在の世代の tick を届ける
func deliverTick(m model) (model, tea.Cmd) {
	next, cmd := m.Update(pomoTickMsg{gen: m.pomo.gen})
	return next.(model), cmd
}

// 時間を進めて、時間切れの tick を届ける
func finishPhase(m model, c *fakeClock) (model, tea.Cmd) {
	c.advance(m.pomo.timeLeft())
	return deliverTick(m)
}

func taskByID(m model, id int) task.Task {
	for _, t := range m.tasks {
		if t.ID == id {
			return t
		}
	}
	return task.Task{}
}

// ---- 開始・紐づけ ----

func TestPomodoroStartsOnSelectedTask(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, keyDown) // 2件目(B, ID=2)
	m, cmd := press(m, char("p"))

	if m.pomo.state != pomoRunning || cmd == nil {
		t.Fatalf("開始できていません: state=%v cmd=%v", m.pomo.state, cmd)
	}
	if m.pomo.taskID != 2 {
		t.Fatalf("選択中のタスクに紐づいていません: taskID=%d", m.pomo.taskID)
	}
	if m.mode != modeNormal || len(m.tasks) != 4 {
		t.Fatalf("タスク側の状態が変わっています")
	}
}

func TestPomodoroPauseResumeKeepsBinding(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p")) // A(ID=1)で開始
	c.advance(10 * time.Minute)
	m = pressAll(m, keyDown) // 選択を移しても…

	m, _ = press(m, char("p")) // 一時停止
	if m.pomo.state != pomoPaused || m.pomo.timeLeft() != 15*time.Minute {
		t.Fatalf("一時停止: state=%v left=%v", m.pomo.state, m.pomo.timeLeft())
	}

	c.advance(time.Hour) // 停止中は進まない
	m, _ = press(m, char("p"))

	if m.pomo.state != pomoRunning || m.pomo.timeLeft() != 15*time.Minute {
		t.Fatalf("再開: state=%v left=%v", m.pomo.state, m.pomo.timeLeft())
	}
	if m.pomo.taskID != 1 {
		t.Fatalf("再開で紐づけが変わりました: %d", m.pomo.taskID)
	}
}

func TestPomodoroRebindsAfterReset(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	m, _ = press(m, char("x"))
	if m.pomo.state != pomoIdle || m.pomo.taskID != 0 || m.pomo.timeLeft() != 25*time.Minute {
		t.Fatalf("リセット: state=%v taskID=%d left=%v", m.pomo.state, m.pomo.taskID, m.pomo.timeLeft())
	}

	m = pressAll(m, keyDown)
	m, _ = press(m, char("p"))
	if m.pomo.taskID != 2 {
		t.Fatalf("新しい選択に紐づくべきです: %d", m.pomo.taskID)
	}
}

func TestPomodoroWithNoTasks(t *testing.T) {
	m, c := newTimerTestModel(t, nil)

	m, _ = press(m, char("p"))
	if m.pomo.state != pomoRunning || m.pomo.taskID != 0 {
		t.Fatalf("タスクが無くても開始できるはず: state=%v taskID=%d", m.pomo.state, m.pomo.taskID)
	}

	m, _ = finishPhase(m, c)
	if m.pomo.phase != phaseShortBreak || m.notice == "" {
		t.Fatalf("完了処理: phase=%v notice=%q", m.pomo.phase, m.notice)
	}
	if _, err := os.Stat(m.path); err == nil {
		t.Fatalf("記録するタスクが無いのに保存されました")
	}
}

// ---- 完了・記録 ----

func TestFocusCompleteCreditsBoundTask(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p")) // A(ID=1)で開始

	// 集中中に別のタスク・別の列へ移動しても、記録は A に付く
	m = pressAll(m, keyRight, keyDown)
	column, cursor := m.column, m.cursor

	m, cmd := finishPhase(m, c)

	if got := taskByID(m, 1).Pomodoros; got != 1 {
		t.Fatalf("A の回数: got=%d, want=1", got)
	}
	for _, id := range []int{2, 3, 4} {
		if got := taskByID(m, id).Pomodoros; got != 0 {
			t.Fatalf("ID=%d に誤って記録されました: %d", id, got)
		}
	}
	if m.pomo.phase != phaseShortBreak || m.pomo.state != pomoIdle || m.pomo.cycleDone != 1 {
		t.Fatalf("休憩へ切り替わっていません: %+v", m.pomo)
	}
	if cmd == nil {
		t.Fatalf("終了音のコマンドがありません")
	}
	if !strings.Contains(m.notice, `"A"`) || !strings.Contains(m.notice, "1 pomodoro") {
		t.Fatalf("お知らせ: %q", m.notice)
	}
	// 選択位置はユーザーの操作のまま
	if m.column != column || m.cursor != cursor {
		t.Fatalf("選択位置が変わりました: %d,%d → %d,%d", column, cursor, m.column, m.cursor)
	}

	// ファイルにも保存されている
	saved, err := loadTasks(m.path)
	if err != nil {
		t.Fatal(err)
	}
	if saved[0].ID != 1 || saved[0].Pomodoros != 1 {
		t.Fatalf("保存内容: %+v", saved[0])
	}
}

func TestBreakDoesNotCredit(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c) // 集中 → 短い休憩

	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c) // 休憩 → 集中

	if m.pomo.phase != phaseFocus || taskByID(m, 1).Pomodoros != 1 {
		t.Fatalf("phase=%v 回数=%d", m.pomo.phase, taskByID(m, 1).Pomodoros)
	}
	if !strings.Contains(m.notice, "Break is over") {
		t.Fatalf("お知らせ: %q", m.notice)
	}
}

func TestFourFocusesLeadToLongBreak(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	for i := 1; i <= 4; i++ {
		m, _ = press(m, char("p"))
		m, _ = finishPhase(m, c) // 集中
		if i < 4 {
			m, _ = press(m, char("p"))
			m, _ = finishPhase(m, c) // 短い休憩
		}
	}

	if got := taskByID(m, 1).Pomodoros; got != 4 {
		t.Fatalf("4回やり切ったので 4 のはず: %d", got)
	}
	if m.pomo.phase != phaseLongBreak || m.pomo.timeLeft() != 15*time.Minute {
		t.Fatalf("長い休憩のはず: phase=%v left=%v", m.pomo.phase, m.pomo.timeLeft())
	}
}

func TestSkipAndResetDoNotCredit(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	c.advance(20 * time.Minute)
	m, _ = press(m, char("s"))
	if m.pomo.phase != phaseShortBreak || taskByID(m, 1).Pomodoros != 0 || m.pomo.cycleDone != 0 {
		t.Fatalf("スキップが記録されています")
	}

	m, _ = press(m, char("s")) // 休憩 → 集中
	m, _ = press(m, char("p"))
	c.advance(20 * time.Minute)
	m, _ = press(m, char("x"))
	if taskByID(m, 1).Pomodoros != 0 {
		t.Fatalf("リセットが記録されています")
	}

	if _, err := os.Stat(m.path); err == nil {
		t.Fatalf("記録が無いのに保存されました")
	}
}

func TestTaskDeletedWhileRunning(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p")) // A(ID=1)
	m = pressAll(m, char("d"), char("y"))
	if len(m.tasks) != 3 {
		t.Fatalf("削除されていません")
	}

	// 実行中の表示は壊れない
	if out := ansi.Strip(m.View().Content); !strings.Contains(out, "Task: (deleted task)") {
		t.Fatalf("削除済みタスクの表示:\n%s", out)
	}

	// 完了しても、パニックせず記録もされない
	m, _ = finishPhase(m, c)
	for _, tk := range m.tasks {
		if tk.Pomodoros != 0 {
			t.Fatalf("別のタスクに記録されました: %+v", tk)
		}
	}
	if m.pomo.phase != phaseShortBreak || m.notice == "" {
		t.Fatalf("休憩へ進むべきです: %v", m.pomo.phase)
	}
}

func TestStaleTickIgnored(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	oldGen := m.pomo.gen
	m, _ = press(m, char("p")) // 一時停止
	m, _ = press(m, char("p")) // すぐ再開

	next, cmd := m.Update(pomoTickMsg{gen: oldGen})
	if cmd != nil || next.(model).pomo.state != pomoRunning {
		t.Fatalf("古い tick が処理されました")
	}
	if _, cmd := deliverTick(m); cmd == nil {
		t.Fatalf("現在の tick が処理されていません")
	}
}

func TestAutoStartsNextPhase(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m.pomo.cfg.auto = true

	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c)

	if m.pomo.phase != phaseShortBreak || m.pomo.state != pomoRunning {
		t.Fatalf("自動開始されていません: %v %v", m.pomo.phase, m.pomo.state)
	}
}

// ---- 他のモードとの共存 ----

func TestTimerRunsDuringFormAndConfirm(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))

	// 追加フォームを開いたまま時間切れ
	m = pressAll(m, char("a"), char("x"))
	c.advance(25 * time.Minute)
	m, _ = deliverTick(m)

	if m.mode != modeAdd || m.formTask.Title != "x" {
		t.Fatalf("入力中の状態が失われました: mode=%v title=%q", m.mode, m.formTask.Title)
	}
	if taskByID(m, 1).Pomodoros != 1 || m.pomo.phase != phaseShortBreak {
		t.Fatalf("フォーム中にタイマーが止まりました")
	}

	// フォーム画面でもお知らせとタイマーの状況が見える
	m, _ = press(m, char("p")) // 入力文字として扱われる（タイマーは操作されない）
	if m.pomo.state != pomoIdle || m.formTask.Title != "xp" {
		t.Fatalf("フォーム内の p は文字入力のはず: state=%v title=%q", m.pomo.state, m.formTask.Title)
	}

	// 削除確認中でも進む
	m = pressAll(m, keyEsc)
	m, _ = press(m, char("p"))
	m = pressAll(m, char("d"))
	c.advance(5 * time.Minute)
	m, _ = deliverTick(m)
	if m.mode != modeConfirmDelete || m.pomo.phase != phaseFocus {
		t.Fatalf("削除確認中にタイマーが止まりました: mode=%v phase=%v", m.mode, m.pomo.phase)
	}
}

func TestTimerKeysAreTypedInForm(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"), char("p"), char("x"), char("s"))

	if m.formTask.Title != "pxs" || m.pomo.state != pomoIdle || m.pomo.phase != phaseFocus {
		t.Fatalf("title=%q state=%v phase=%v", m.formTask.Title, m.pomo.state, m.pomo.phase)
	}
}

func TestCtrlCStillQuitsWithTimerRunning(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))

	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Fatal("タイマー実行中に Ctrl+C が効きません")
	}
}

func TestNoticeClearedOnNextKey(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c)

	if m.notice == "" {
		t.Fatal("お知らせが出ていません")
	}
	m, _ = press(m, keyDown)
	if m.notice != "" {
		t.Fatalf("次のキー入力で消えるべきです: %q", m.notice)
	}
}

// ---- 保存形式の互換性 ----

func TestPomodorosJSONCompat(t *testing.T) {
	// 0 のときは保存しない（既存の tasks.json と同じ形式のまま）
	data, _ := json.Marshal(task.Task{ID: 1, Title: "a"})
	if strings.Contains(string(data), "Pomodoros") {
		t.Fatalf("0 のときはキーを出力しないはず: %s", data)
	}

	data, _ = json.Marshal(task.Task{ID: 1, Title: "a", Pomodoros: 3})
	if !strings.Contains(string(data), `"Pomodoros":3`) {
		t.Fatalf("回数が出力されていません: %s", data)
	}

	// 旧形式（フィールド無し）の読み込み
	var old task.Task
	if err := json.Unmarshal([]byte(`{"ID":1,"Title":"a","Status":"未着手","Priority":"中"}`), &old); err != nil || old.Pomodoros != 0 {
		t.Fatalf("旧形式の読み込み: %+v, err=%v", old, err)
	}
}

// ---- 描画 ----

func TestViewShowsTimerPanelRightOfDetails(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m.tasks[0].Pomodoros = 3

	lines := strings.Split(ansi.Strip(m.View().Content), "\n")

	find := func(s string) (line, col int) {
		for i, l := range lines {
			if idx := strings.Index(l, s); idx >= 0 {
				return i, ansi.StringWidth(l[:idx])
			}
		}
		t.Fatalf("%q が見つかりません:\n%s", s, strings.Join(lines, "\n"))
		return
	}

	detailsLine, detailsCol := find("Title :")
	timerLine, timerCol := find("FOCUS")
	if detailsLine != timerLine {
		t.Errorf("詳細とタイマーが同じ高さに並んでいません: %d vs %d", detailsLine, timerLine)
	}
	if timerCol <= detailsCol {
		t.Errorf("タイマーが詳細の右にありません: details=%d timer=%d", detailsCol, timerCol)
	}

	find("READY")
	find("25:00")
	find("p: start on selected task")
	find("Pomodoro 3")
	find("[ ][ ][ ][ ]")

	// 実行中
	m, _ = press(m, char("p"))
	c.advance(30 * time.Second)
	out := ansi.Strip(m.View().Content)
	for _, want := range []string{"RUNNING", "24:30", "Task: A", "  2%"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	// 休憩に入ると色・ラベルが変わる
	m, _ = finishPhase(m, c)
	out = ansi.Strip(m.View().Content)
	for _, want := range []string{"SHORT BREAK", "[#][ ][ ][ ]", "Next: Focus 25m", "Focus complete!"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}
}

func TestWindowTitleShowsTimer(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())

	if got := m.View().WindowTitle; got != "Task Manager" {
		t.Errorf("開始前: %q", got)
	}

	m, _ = press(m, char("p"))
	c.advance(time.Minute)
	if got := m.View().WindowTitle; got != "24:00 FOCUS - Task Manager" {
		t.Errorf("実行中: %q", got)
	}

	m, _ = press(m, char("p"))
	if got := m.View().WindowTitle; got != "24:00 FOCUS - Task Manager" {
		t.Errorf("一時停止中: %q", got)
	}
}

// ポップアップを開いても、背景のタイマーパネルは見えたまま（専用の行は不要）
func TestPopupKeepsTimerVisible(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	c.advance(30 * time.Second)

	out := ansi.Strip(pressAll(m, char("a")).View().Content)

	for _, want := range []string{"Add Task", "RUNNING", "24:30", "Task: A"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Timer:") {
		t.Errorf("専用のタイマー行はもう出さないはずです")
	}
}

// タイマーが動いている状態でも、どの画面・端末サイズでもはみ出さない
func TestViewFitsTerminalWithTimer(t *testing.T) {
	sizes := [][2]int{{80, 15}, {81, 16}, {80, 24}, {100, 30}, {120, 50}, {200, 60}}

	for _, sz := range sizes {
		base, c := newTimerTestModel(t, manyTasks(30))
		base.width, base.height = sz[0], sz[1]
		base.tasks[0].Title = strings.Repeat("とても長い日本語のタイトル", 6)
		base.tasks[0].Pomodoros = 12
		base.tasks[0].DueDate = "2020-01-01"
		base.pomo.cfg.cycles = 8

		running, _ := press(base, char("p"))
		c.advance(7*time.Minute + 3*time.Second)

		views := map[string]model{"idle": base, "running": running}

		notice := running
		notice.notice = "Focus complete! " + strings.Repeat("x", 200)
		views["notice"] = notice

		errored := running
		errored.errorMsg = "Failed to save tasks: " + strings.Repeat("x", 200)
		views["error"] = errored

		views["form"] = pressAll(running, char("a"), char("x"))
		views["edit"] = pressAll(running, char("e"))
		views["confirm"] = pressAll(running, char("d"))

		long := running
		long.pomo.phase = phaseLongBreak
		long.pomo.cycleDone = 8
		views["longBreak"] = long

		deleted := running
		deleted.tasks = deleted.tasks[1:] // 紐づけたタスクが無い
		views["deleted"] = deleted

		for name, m := range views {
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) > sz[1] {
				t.Errorf("%dx%d %s: 行数が端末の高さを超えています: %d", sz[0], sz[1], name, len(lines))
			}
			for i, l := range lines {
				if w := ansi.StringWidth(l); w > sz[0] {
					t.Errorf("%dx%d %s: %d行目が端末の幅を超えています: %d\n%s", sz[0], sz[1], name, i+1, w, ansi.Strip(l))
				}
			}
		}

		// 通常画面は高さをちょうど使い切る（下段が2パネルになっても崩れない）
		if got := len(strings.Split(running.View().Content, "\n")); got != sz[1] {
			t.Errorf("%dx%d: 画面の高さを使い切っていません: %d", sz[0], sz[1], got)
		}
	}
}

func TestSmallTerminalMessageUsesNewMinimum(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m.width, m.height = minWidth-1, 30
	if out := m.View().Content; !strings.Contains(out, "too small") {
		t.Errorf("幅が足りないときのメッセージがありません")
	}
	m.width, m.height = 100, minHeight-1
	if out := m.View().Content; !strings.Contains(out, "too small") {
		t.Errorf("高さが足りないときのメッセージがありません")
	}
	m.width, m.height = minWidth, minHeight
	if out := m.View().Content; strings.Contains(out, "too small") {
		t.Errorf("最小サイズちょうどでは表示できるはずです")
	}
}

func TestPomoConfigValidate(t *testing.T) {
	if err := defaultPomoConfig().validate(); err != nil {
		t.Fatalf("既定値が不正: %v", err)
	}

	bad := []func(*pomoConfig){
		func(c *pomoConfig) { c.focus = 0 },
		func(c *pomoConfig) { c.shortBreak = -time.Minute },
		func(c *pomoConfig) { c.longBreak = 0 },
		func(c *pomoConfig) { c.cycles = 0 },
	}
	for i, mutate := range bad {
		cfg := defaultPomoConfig()
		mutate(&cfg)
		if cfg.validate() == nil {
			t.Errorf("ケース%d: エラーを期待しました", i)
		}
	}
}

func TestFormatClock(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{25 * time.Minute, "25:00"},
		{25*time.Minute - 200*time.Millisecond, "25:00"}, // 開始直後はまだ 25:00
		{59 * time.Second, "00:59"},
		{time.Millisecond, "00:01"}, // 0秒になるまで 00:00 は出さない
		{0, "00:00"},
		{-time.Second, "00:00"},
	}
	for _, tt := range tests {
		if got := formatClock(tt.d); got != tt.want {
			t.Errorf("formatClock(%v): got=%q, want=%q", tt.d, got, tt.want)
		}
	}
}

// どの端末幅でも「q Quit」まで表示される。広ければ x / s も表示される。
func TestBoardHelpFitsWidth(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	for _, w := range []int{minWidth, 80, 90, 100, 200} {
		m.width, m.height = w, 30
		help := ansi.Strip(m.boardHelp())

		if ansi.StringWidth(help) > w {
			t.Errorf("幅%d: ヘルプがはみ出しています: %d", w, ansi.StringWidth(help))
		}
		if !strings.HasSuffix(help, "q Quit") || !strings.Contains(help, "p Timer") {
			t.Errorf("幅%d: ヘルプが途中で切れています: %q", w, help)
		}
		if !strings.Contains(help, "t Config") {
			t.Errorf("幅%d: タイマー設定のキーがヘルプにありません: %q", w, help)
		}
	}

	m.width = 200
	if help := m.boardHelp(); !strings.Contains(help, "x Reset") || !strings.Contains(help, "s Skip") {
		t.Errorf("幅が広いときは x / s も表示するはず: %q", help)
	}

	// 実際の画面の最終行にも出ている
	m.width, m.height = minWidth, 20
	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "q Quit") {
		t.Errorf("最終行が切れています: %q", last)
	}
}
