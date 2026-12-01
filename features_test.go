package main

import (
	"encoding/json"
	"learning-go/task"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ============================================================
// 保存先（プログラムと同じ場所）
// ============================================================

func TestIsGoRunPath(t *testing.T) {
	yes := []string{
		"/tmp/go-build123456/b001/exe/taskboard",
		"/var/folders/xy/T/go-build42/b001/exe/learning-go",
		"/home/me/.cache/go-build9/x",
	}
	no := []string{
		"/home/me/bin/taskboard",
		"/home/me/go-builder/taskboard", // 利用者が付けた名前
		"/home/me/go-build/taskboard",   // 数字が続かない
		"/opt/go-build-tools/taskboard",
		"/home/me/go-build1x/taskboard",
		"",
	}

	for _, p := range yes {
		if !isGoRunPath(p) {
			t.Errorf("%q: go run の一時ファイルと判定されるはず", p)
		}
	}
	for _, p := range no {
		if isGoRunPath(p) {
			t.Errorf("%q: 一時ファイルと誤判定されました", p)
		}
	}
}

func TestDataDirIsProgramDirectory(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bin", "taskboard")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	want, _ := filepath.EvalSymlinks(filepath.Dir(exe))

	// 作業ディレクトリが別の場所でも、プログラムのある場所になる
	if got := dataDirFor(exe, "/somewhere/else"); got != want {
		t.Errorf("got=%q, want=%q", got, want)
	}

	// 実行ファイルがまだ存在しない・解決できないパスでも、そのディレクトリ
	ghost := filepath.Join(dir, "ghost", "taskboard")
	if got := dataDirFor(ghost, "/cwd"); got != filepath.Dir(ghost) {
		t.Errorf("存在しないパス: got=%q", got)
	}
}

func TestDataDirFollowsSymlinkToRealLocation(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	linkDir := filepath.Join(root, "links")
	for _, d := range []string{realDir, linkDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	exe := filepath.Join(realDir, "taskboard")
	link := filepath.Join(linkDir, "tb")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, link); err != nil {
		t.Skip("シンボリックリンクを作れない環境です")
	}

	want, _ := filepath.EvalSymlinks(realDir)
	if got := dataDirFor(link, "/cwd"); got != want {
		t.Errorf("リンクではなく実体の場所になるはず: got=%q, want=%q", got, want)
	}
}

func TestDataDirUsesWorkingDirectoryForGoRun(t *testing.T) {
	exe := "/tmp/go-build3141592/b001/exe/learning-go"

	if got := dataDirFor(exe, "/home/me/project"); got != "/home/me/project" {
		t.Errorf("go run のときは作業ディレクトリのはず: %q", got)
	}
	if got := dataDirFor("", "/home/me/project"); got != "/home/me/project" {
		t.Errorf("実行ファイルの場所が分からないときも作業ディレクトリ: %q", got)
	}
}

func TestDefaultPaths(t *testing.T) {
	tasks, settings := defaultTasksPath(), defaultSettingsPath()

	if filepath.Base(tasks) != "tasks.json" || filepath.Base(settings) != "settings.json" {
		t.Errorf("ファイル名: %q %q", tasks, settings)
	}
	// 2つは同じディレクトリ（= プログラムのある場所）に置かれる
	if filepath.Dir(tasks) != filepath.Dir(settings) || filepath.Dir(tasks) != dataDir() {
		t.Errorf("保存先が揃っていません: %q %q %q", tasks, settings, dataDir())
	}
}

func TestPickSettingsLoadPath(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "new", "settings.json")
	legacy := filepath.Join(dir, "legacy", "settings.json")

	touch := func(p string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// どちらも無い
	if got := pickSettingsLoadPath(newPath, false, legacy); got != newPath {
		t.Errorf("どちらも無い: %q", got)
	}

	// 以前の場所にだけある → 引き継ぐ
	touch(legacy)
	if got := pickSettingsLoadPath(newPath, false, legacy); got != legacy {
		t.Errorf("以前の場所から引き継ぐはず: %q", got)
	}

	// 場所を指定したときは、引き継がない
	if got := pickSettingsLoadPath(newPath, true, legacy); got != newPath {
		t.Errorf("明示した場所が優先: %q", got)
	}

	// 以前の場所が分からない環境
	if got := pickSettingsLoadPath(newPath, false, ""); got != newPath {
		t.Errorf("legacy が空: %q", got)
	}

	// 新しい場所にもあれば、新しい場所が優先
	touch(newPath)
	if got := pickSettingsLoadPath(newPath, false, legacy); got != newPath {
		t.Errorf("新しい場所が優先: %q", got)
	}
}

// ============================================================
// 集中を始めたタスクを「処理中」へ自動で移す
// ============================================================

func newMoveModel(t *testing.T, tasks []task.Task) (model, *fakeClock) {
	t.Helper()
	m, c := newTimerTestModel(t, tasks)
	m.pomo.cfg.moveOnStart = true
	return m, c
}

func TestStartingFocusMovesTodoTaskToInProgress(t *testing.T) {
	m, _ := newMoveModel(t, sampleTasks())

	m, cmd := press(m, char("p")) // A(ID=1, 未着手)で開始

	if cmd == nil || m.pomo.state != pomoRunning || m.pomo.taskID != 1 {
		t.Fatalf("タイマーが開始されていません")
	}
	if got := taskByID(m, 1).Status; got != task.StatusInProgress {
		t.Fatalf("処理中へ移るはず: %s", got)
	}

	// 選択も追従し、同じタスクを指している
	if sel, ok := m.selectedTask(); !ok || sel.ID != 1 || m.column != 1 {
		t.Fatalf("選択が追従していません: column=%d sel=%+v", m.column, sel)
	}
	if want := `Moved "A" to 処理中.`; m.notice != want {
		t.Fatalf("notice=%q, want=%q", m.notice, want)
	}

	// 保存されている
	saved, err := loadTasks(m.path)
	if err != nil || saved[0].Status != task.StatusInProgress {
		t.Fatalf("保存内容: %+v err=%v", saved, err)
	}

	// 画面にも反映（処理中の列に移り、詳細も処理中）
	out := strings.Join(plain(m.View().Content), "\n")
	for _, want := range []string{"処理中 (2)", "未着手 (1)", "Info  : 処理中", `Moved "A" to 処理中.`, "RUNNING"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}
}

func TestStartingFocusDoesNotMoveOtherStatuses(t *testing.T) {
	tasks := sampleTasks()
	tasks = append(tasks, task.Task{ID: 5, Title: "E", Status: task.StatusProcessed, Priority: task.PriorityLow})

	cases := []struct {
		name   string
		column int
		want   task.Status
		id     int
	}{
		{"処理中", 1, task.StatusInProgress, 3},
		{"処理済", 2, task.StatusProcessed, 5},
		{"完了", 3, task.StatusCompleted, 4},
	}

	for _, tc := range cases {
		m, _ := newMoveModel(t, tasks)
		for i := 0; i < tc.column; i++ {
			m, _ = press(m, keyRight)
		}

		m, _ = press(m, char("p"))

		if got := taskByID(m, tc.id).Status; got != tc.want {
			t.Errorf("%s: ステータスが変わりました: %s", tc.name, got)
		}
		if m.notice != "" || m.pomo.state != pomoRunning || m.pomo.taskID != tc.id {
			t.Errorf("%s: notice=%q state=%v taskID=%d", tc.name, m.notice, m.pomo.state, m.pomo.taskID)
		}
		if _, err := os.Stat(m.path); err == nil {
			t.Errorf("%s: 変更が無いのに保存されました", tc.name)
		}
	}
}

func TestMoveOnStartCanBeDisabled(t *testing.T) {
	m, _ := newMoveModel(t, sampleTasks())
	m.pomo.cfg.moveOnStart = false

	m, _ = press(m, char("p"))

	if taskByID(m, 1).Status != task.StatusTodo || m.column != 0 || m.notice != "" {
		t.Fatalf("無効のときは動かさないはず: %+v", taskByID(m, 1))
	}
}

// 再開・休憩・一時停止では動かさない
func TestMoveOnStartOnlyWhenStartingFocus(t *testing.T) {
	m, c := newMoveModel(t, sampleTasks())

	m, _ = press(m, char("p")) // A を処理中へ移して開始
	m, _ = press(m, char("H")) // ユーザーが A を未着手へ戻す
	if taskByID(m, 1).Status != task.StatusTodo {
		t.Fatalf("前提: A を未着手に戻せていません")
	}

	m, _ = press(m, char("p")) // 一時停止
	m, _ = press(m, char("p")) // 再開
	if taskByID(m, 1).Status != task.StatusTodo || m.pomo.state != pomoRunning {
		t.Fatalf("一時停止・再開では動かさないはず: %s", taskByID(m, 1).Status)
	}

	// 集中を終えて休憩に入り、未着手のタスクを選んで休憩を始めても動かさない
	m, _ = finishPhase(m, c)
	m = pressAll(m, keyLeft, keyLeft, keyLeft) // 先頭の列へ
	if sel, _ := m.selectedTask(); sel.Status != task.StatusTodo {
		t.Fatalf("前提: 未着手のタスクを選べていません: %+v", sel)
	}
	m, _ = press(m, char("p"))
	if m.pomo.phase != phaseShortBreak || m.pomo.state != pomoRunning {
		t.Fatalf("休憩が始まっていません: %v %v", m.pomo.phase, m.pomo.state)
	}
	for _, id := range []int{1, 2} {
		if taskByID(m, id).Status != task.StatusTodo {
			t.Fatalf("休憩の開始でタスクが動きました: ID=%d %s", id, taskByID(m, id).Status)
		}
	}
}

func TestMoveOnStartWithResetAndNoTasks(t *testing.T) {
	m, _ := newMoveModel(t, sampleTasks())

	m, _ = press(m, char("p")) // A を移して開始
	m, _ = press(m, char("x")) // リセット
	m = pressAll(m, keyLeft, keyDown, char("p"))

	if sel, _ := m.selectedTask(); sel.ID != 2 || sel.Status != task.StatusInProgress {
		t.Fatalf("次の未着手タスクも移るはず: %+v", sel)
	}

	// タスクが無くても動く
	empty, _ := newMoveModel(t, nil)
	empty, _ = press(empty, char("p"))
	if empty.pomo.state != pomoRunning || empty.pomo.taskID != 0 {
		t.Fatalf("タスクが無くても開始できるはず")
	}
}

func TestMoveOnStartThenCreditsTheSameTask(t *testing.T) {
	m, c := newMoveModel(t, sampleTasks())

	m, _ = press(m, char("p"))
	m, _ = finishPhase(m, c)

	if got := taskByID(m, 1); got.Pomodoros != 1 || got.Status != task.StatusInProgress {
		t.Fatalf("移動したタスクに記録されるはず: %+v", got)
	}
}

func TestMoveOnStartIsAvailableInSettings(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks()) // テスト用モデルは Off で始まる

	m = pressAll(m, char("t"))
	m = pressAll(m, tabs(5)...)
	m = pressAll(m, keyRight)
	m, _ = press(m, keyEnter)

	if !m.pomo.cfg.moveOnStart {
		t.Fatalf("設定画面で有効にできるはず")
	}

	m, _ = press(m, char("p"))
	if taskByID(m, 1).Status != task.StatusInProgress {
		t.Fatalf("設定が反映されていません")
	}
}

// ============================================================
// 設定: 自動移動の保存・読み込み・起動オプション
// ============================================================

func TestMoveOnStartPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	for _, want := range []bool{true, false} {
		cfg := defaultPomoConfig()
		cfg.moveOnStart = want

		if err := savePomoConfig(path, cfg); err != nil {
			t.Fatal(err)
		}

		data, _ := os.ReadFile(path)
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil || raw["move_on_start"] != want {
			t.Fatalf("move_on_start=%v が保存されていません: %s", want, data)
		}

		// base と逆の値でも、ファイルの値が使われる
		base := defaultPomoConfig()
		base.moveOnStart = !want
		got, err := loadPomoConfig(path, base)
		if err != nil || got.moveOnStart != want {
			t.Fatalf("読み込み: got=%v want=%v err=%v", got.moveOnStart, want, err)
		}
	}
}

// 以前の版が保存した設定ファイル（move_on_start が無い）でも読め、既定値（有効）になる
func TestLoadOldSettingsFileWithoutMoveOnStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	old := `{"focus": "40m", "short": "3m", "long": "1m30s", "cycles": 2, "auto": true}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := loadPomoConfig(path, defaultPomoConfig())
	if err != nil {
		t.Fatal(err)
	}

	want := pomoConfig{focus: 40 * time.Minute, shortBreak: 3 * time.Minute, longBreak: 90 * time.Second, cycles: 2, auto: true, moveOnStart: true,
		dueSoonDays: 3, sort: task.SortManual}
	if got != want {
		t.Fatalf("got=%+v\nwant=%+v", got, want)
	}
}

func TestBuildConfigAutoMoveFlag(t *testing.T) {
	saved := defaultPomoConfig() // moveOnStart: true
	flags := defaultPomoConfig()
	flags.moveOnStart = false

	if got := buildConfig(saved, flags, map[string]bool{}); !got.moveOnStart {
		t.Errorf("指定しなければ保存済みの値のはず")
	}
	if got := buildConfig(saved, flags, map[string]bool{"auto-move": true}); got.moveOnStart {
		t.Errorf("-auto-move=false を指定したら無効になるはず")
	}
}

func TestSettingsFormRoundTripWithMove(t *testing.T) {
	for _, move := range []bool{true, false} {
		cfg := defaultPomoConfig()
		cfg.moveOnStart = move

		got, _, err := newSettingsForm(cfg).toConfig()
		if err != nil || got != cfg {
			t.Errorf("往復で変わりました: got=%+v err=%v", got, err)
		}
	}
}

func TestSettingsPopupShowsAutoMove(t *testing.T) {
	m, _ := newMoveModel(t, sampleTasks())
	m = pressAll(m, char("t"))

	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "Auto-move   On") {
		t.Errorf("Auto-move の項目がありません:\n%s", out)
	}
}

// ============================================================
// Space: ステータス変更メニュー
// ============================================================

func TestSpaceOpensStatusMenu(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, keySpace)

	if m.mode != modeStatusMenu || m.selectCursor != 0 {
		t.Fatalf("メニューが開いていません: mode=%v cursor=%d", m.mode, m.selectCursor)
	}

	lines := plain(m.View().Content)
	out := strings.Join(lines, "\n")

	for _, want := range []string{
		"╭─ Move Task ─", "│ A ", "1 未着手  (now)", "2 処理中", "3 処理済", "4 完了",
		"↑/↓ Select", "Esc Back", // 下部のヘルプ
		"未着手 (2)", "╭─ Details ─", // 背景
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	w, h := m.width, m.height
	bw := min(statusMenuWidth, w-4)
	assertBoxAt(t, ansi.Strip(m.View().Content), (w-bw)/2, (h-statusMenuLines)/2, bw, statusMenuLines, "statusMenu")

	// 背景は薄くなる
	if raw := m.View().Content; !strings.Contains(strings.Split(raw, "\n")[0], "38;5;240") {
		t.Errorf("背景が薄くなっていません")
	}
}

func TestStatusMenuChoose(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, keySpace, keyDown, keyDown) // 処理済
	m, _ = press(m, keyEnter)

	if m.mode != modeNormal || taskByID(m, 1).Status != task.StatusProcessed {
		t.Fatalf("mode=%v status=%s", m.mode, taskByID(m, 1).Status)
	}
	// 選択が追従し、保存されている
	if sel, ok := m.selectedTask(); !ok || sel.ID != 1 || m.column != 2 || m.cursor != 0 {
		t.Fatalf("選択が追従していません: column=%d cursor=%d", m.column, m.cursor)
	}
	if saved, err := loadTasks(m.path); err != nil || saved[0].Status != task.StatusProcessed {
		t.Fatalf("保存内容: %+v err=%v", saved, err)
	}
}

func TestStatusMenuQuickKeysAndNavigation(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, keySpace)

	// 範囲外の数字・他の文字は無視（メニューは開いたまま）
	m = pressAll(m, char("0"), char("5"), char("9"), char("x"), keyTab)
	if m.mode != modeStatusMenu || taskByID(m, 1).Status != task.StatusTodo {
		t.Fatalf("範囲外のキーで変わりました: mode=%v", m.mode)
	}

	// 上下端で止まる / j k
	m = pressAll(m, keyUp)
	if m.selectCursor != 0 {
		t.Fatalf("上端: %d", m.selectCursor)
	}
	m = pressAll(m, char("j"), char("j"), char("j"), char("j"), char("j"))
	if m.selectCursor != 3 {
		t.Fatalf("下端: %d", m.selectCursor)
	}
	m = pressAll(m, char("k"))
	if m.selectCursor != 2 {
		t.Fatalf("k: %d", m.selectCursor)
	}

	// Space でも決定できる
	m = pressAll(m, keySpace)
	if m.mode != modeNormal || taskByID(m, 1).Status != task.StatusProcessed {
		t.Fatalf("Space で決定できません")
	}

	// 数字キーで直接
	m = pressAll(m, keySpace, char("4"))
	if taskByID(m, 1).Status != task.StatusCompleted || m.mode != modeNormal || m.column != 3 {
		t.Fatalf("4 で完了になるはず: %s column=%d", taskByID(m, 1).Status, m.column)
	}
}

func TestStatusMenuCancelAndNoChange(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	// Esc
	m = pressAll(m, keySpace, keyDown, keyEsc)
	if m.mode != modeNormal || taskByID(m, 1).Status != task.StatusTodo {
		t.Fatalf("Esc でキャンセルされていません")
	}
	if _, err := os.Stat(m.path); err == nil {
		t.Fatalf("キャンセルしたのに保存されました")
	}

	// 今のステータスを選んでも、何も変わらず保存もしない
	m = pressAll(m, keySpace, keyEnter)
	if m.mode != modeNormal || taskByID(m, 1).Status != task.StatusTodo {
		t.Fatalf("同じステータスを選んだだけ")
	}
	if _, err := os.Stat(m.path); err == nil {
		t.Fatalf("変更が無いのに保存されました")
	}
}

func TestStatusMenuInitialCursorAndEmpty(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, keyRight, keySpace) // C(処理中)
	if m.selectCursor != 1 {
		t.Fatalf("現在のステータスが選ばれた状態で開くはず: %d", m.selectCursor)
	}
	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "2 処理中  (now)") {
		t.Fatalf("(now) が現在のステータスに付いていません:\n%s", out)
	}

	// タスクが無い列では開かない
	m = pressAll(m, keyEsc, keyRight, keySpace) // 処理済は空
	if m.mode != modeNormal {
		t.Fatalf("タスクが無いのにメニューが開きました")
	}
}

func TestStatusMenuCapturesKeys(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, keySpace)

	for _, k := range []string{"a", "e", "d", "t", "p", "q", "x", "s", "n"} {
		var cmd tea.Cmd
		m, cmd = press(m, char(k))
		if isQuit(cmd) || m.mode != modeStatusMenu || m.pomo.state != pomoIdle {
			t.Fatalf("メニュー中に %q が効きました: mode=%v", k, m.mode)
		}
	}

	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Fatalf("メニュー中も Ctrl+C で終了できるはず")
	}
}

func TestTimerRunsWhileStatusMenuOpen(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	m = pressAll(m, keySpace)

	c.advance(25 * time.Minute)
	m, _ = deliverTick(m)

	if m.mode != modeStatusMenu || taskByID(m, 1).Pomodoros != 1 {
		t.Fatalf("メニュー中にタイマーが止まりました")
	}
}

func TestStatusMenuLongTitleAndLayout(t *testing.T) {
	for _, sz := range [][2]int{{80, 15}, {81, 16}, {80, 24}, {120, 50}} {
		tasks := sampleTasks()
		tasks[0].Title = strings.Repeat("とても長い日本語のタイトル", 10)
		m, _ := newTimerTestModel(t, tasks)
		m.width, m.height = sz[0], sz[1]
		m = pressAll(m, keySpace)

		assertFits(t, m.View().Content, sz[0], sz[1], "statusMenu")

		bw := min(statusMenuWidth, sz[0]-4)
		content := ansi.Strip(m.View().Content)
		assertBoxAt(t, content, (sz[0]-bw)/2, (sz[1]-statusMenuLines)/2, bw, statusMenuLines, "statusMenu")

		if !strings.Contains(content, "…") {
			t.Errorf("%dx%d: 長いタイトルは切り詰めるはず", sz[0], sz[1])
		}
	}
}

func TestBoardHelpMentionsStatusMenu(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	for _, w := range []int{minWidth, 80, 100, 200} {
		m.width = w
		if help := m.boardHelp(); !strings.Contains(help, "Space Status") || ansi.StringWidth(help) > w {
			t.Errorf("幅%d: %q", w, help)
		}
	}
}

// ============================================================
// 期限日の日付ピッカー
// ============================================================

func date(y int, mo time.Month, d int) time.Time {
	return time.Date(y, mo, d, 0, 0, 0, 0, time.Local)
}

func TestCalendarWeeks(t *testing.T) {
	flat := func(w [6][7]int) []int {
		var days []int
		for _, row := range w {
			for _, d := range row {
				if d != 0 {
					days = append(days, d)
				}
			}
		}
		return days
	}

	// 具体例（日曜始まり）
	tests := []struct {
		name  string
		year  int
		month time.Month
		first [7]int // 最初の週
		last  int    // 最後の日の位置（週, 曜日）を週*7+曜日で
		days  int
	}{
		{"2026年11月（日曜始まり）", 2026, time.November, [7]int{1, 2, 3, 4, 5, 6, 7}, 4*7 + 1, 30},
		{"2026年12月（火曜始まり）", 2026, time.December, [7]int{0, 0, 1, 2, 3, 4, 5}, 4*7 + 4, 31},
		{"2024年2月（うるう年・木曜始まり）", 2024, time.February, [7]int{0, 0, 0, 0, 1, 2, 3}, 4*7 + 4, 29},
		{"2026年2月（4週ちょうど）", 2026, time.February, [7]int{1, 2, 3, 4, 5, 6, 7}, 3*7 + 6, 28},
		{"2026年8月（6週になる月）", 2026, time.August, [7]int{0, 0, 0, 0, 0, 0, 1}, 5*7 + 1, 31},
	}

	for _, tt := range tests {
		w := calendarWeeks(tt.year, tt.month, time.Local)

		if w[0] != tt.first {
			t.Errorf("%s: 最初の週 %v, want %v", tt.name, w[0], tt.first)
		}
		if got := w[tt.last/7][tt.last%7]; got != tt.days {
			t.Errorf("%s: 最後の日の位置に %d, want %d", tt.name, got, tt.days)
		}
	}

	// どの月でも、1日から末日が順に1回ずつ並ぶ
	for year := 2019; year <= 2032; year++ {
		for month := time.January; month <= time.December; month++ {
			days := flat(calendarWeeks(year, month, time.Local))
			want := time.Date(year, month+1, 0, 0, 0, 0, 0, time.Local).Day()

			if len(days) != want {
				t.Fatalf("%d-%02d: 日数 %d, want %d", year, month, len(days), want)
			}
			for i, d := range days {
				if d != i+1 {
					t.Fatalf("%d-%02d: %d番目が %d", year, month, i, d)
				}
			}
		}
	}
}

func TestAddMonths(t *testing.T) {
	tests := []struct {
		from time.Time
		n    int
		want time.Time
	}{
		{date(2026, 1, 31), 1, date(2026, 2, 28)},  // 末日に丸める
		{date(2024, 1, 31), 1, date(2024, 2, 29)},  // うるう年
		{date(2026, 3, 31), -1, date(2026, 2, 28)}, // 戻る
		{date(2026, 12, 15), 1, date(2027, 1, 15)}, // 年をまたぐ
		{date(2026, 1, 15), -1, date(2025, 12, 15)},
		{date(2026, 5, 31), 1, date(2026, 6, 30)},
		{date(2026, 3, 10), 12, date(2027, 3, 10)},
		{date(2026, 3, 10), -15, date(2024, 12, 10)},
		{date(2026, 3, 10), 0, date(2026, 3, 10)},
	}

	for _, tt := range tests {
		if got := addMonths(tt.from, tt.n); !got.Equal(tt.want) {
			t.Errorf("%s %+d月: got=%s, want=%s", tt.from.Format("2006-01-02"), tt.n, got.Format("2006-01-02"), tt.want.Format("2006-01-02"))
		}
	}
}

func TestDateOnly(t *testing.T) {
	got := dateOnly(time.Date(2026, 11, 28, 23, 59, 59, 999, time.Local))
	if !got.Equal(date(2026, 11, 28)) {
		t.Errorf("got=%v", got)
	}
}

// 期限日の欄まで進んで Space でカレンダーを開く
func openCalendar(t *testing.T, m model) model {
	t.Helper()
	m = pressAll(m, char("a"), keyTab, keyTab, keyTab, keySpace)
	if !m.picking || m.formField != fieldDueDate {
		t.Fatalf("カレンダーが開いていません: picking=%v field=%v", m.picking, m.formField)
	}
	return m
}

func TestDatePickerInitialDate(t *testing.T) {
	// テスト用の時計は 2026-11-28
	cases := []struct{ due, want string }{
		{"", "2026-11-28"},
		{"2026-12-24", "2026-12-24"},
		{" 2026-12-24 ", "2026-12-24"},
		{"abc", "2026-11-28"},
		{"2026-02-30", "2026-11-28"}, // 存在しない日付は今日
	}

	for _, tc := range cases {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
		m.formTask.DueDate = tc.due
		m = pressAll(m, keySpace)

		if got := m.pickDate.Format("2006-01-02"); got != tc.want {
			t.Errorf("due=%q: 初期位置 got=%s, want=%s", tc.due, got, tc.want)
		}
	}
}

func TestDatePickerOnlyOnDueDateField(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"))

	// タイトルの Space は空白
	m = pressAll(m, keySpace)
	if m.picking || m.formTask.Title != " " {
		t.Fatalf("Title の Space は空白入力: picking=%v title=%q", m.picking, m.formTask.Title)
	}

	// メモの Space も空白
	m = pressAll(m, keyTab, keyTab, keyTab, keyTab, keySpace)
	if m.picking || m.formTask.Memo != " " {
		t.Fatalf("Memo の Space は空白入力: picking=%v memo=%q", m.picking, m.formTask.Memo)
	}
}

func TestDatePickerNavigation(t *testing.T) {
	keys := func(names ...string) []tea.KeyPressMsg {
		var out []tea.KeyPressMsg
		for _, n := range names {
			switch n {
			case "left":
				out = append(out, keyLeft)
			case "right":
				out = append(out, keyRight)
			case "up":
				out = append(out, keyUp)
			case "down":
				out = append(out, keyDown)
			case "pgup":
				out = append(out, tea.KeyPressMsg{Code: tea.KeyPgUp})
			case "pgdown":
				out = append(out, tea.KeyPressMsg{Code: tea.KeyPgDown})
			default:
				out = append(out, char(n))
			}
		}
		return out
	}

	tests := []struct {
		name string
		keys []string
		want string
	}{
		{"1日進む", []string{"right"}, "2026-11-29"},
		{"月をまたいで進む", []string{"right", "right", "right"}, "2026-12-01"},
		{"1日戻る", []string{"left"}, "2026-11-27"},
		{"1週間進む（月をまたぐ）", []string{"down"}, "2026-12-05"},
		{"1週間戻る", []string{"up"}, "2026-11-21"},
		{"h l j k（vim風）", []string{"l", "l", "j", "h", "k"}, "2026-11-29"},
		{"翌月", []string{"pgdown"}, "2026-12-28"},
		{"前月", []string{"pgup"}, "2026-10-28"},
		{"] [", []string{"]", "]", "["}, "2026-12-28"},
		{"年をまたぐ", []string{"pgdown", "pgdown"}, "2027-01-28"},
		{"今日に戻る", []string{"pgdown", "down", "down", "t"}, "2026-11-28"},
	}

	for _, tt := range tests {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = openCalendar(t, m)
		m = pressAll(m, keys(tt.keys...)...)

		if got := m.pickDate.Format("2006-01-02"); got != tt.want {
			t.Errorf("%s: got=%s, want=%s", tt.name, got, tt.want)
		}
		if !m.picking {
			t.Errorf("%s: 移動でカレンダーが閉じました", tt.name)
		}
	}

	// 月末の日付で月を移動する（31日 → 2月）
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
	m.formTask.DueDate = "2026-01-31"
	m = pressAll(m, keySpace, tea.KeyPressMsg{Code: tea.KeyPgDown})
	if got := m.pickDate.Format("2006-01-02"); got != "2026-02-28" {
		t.Errorf("1/31 の翌月: %s", got)
	}
}

func TestDatePickerLeapDay(t *testing.T) {
	for _, tc := range []struct{ start, want string }{
		{"2028-02-28", "2028-02-29"}, // うるう年: 2/29 がある
		{"2027-02-28", "2027-03-01"}, // 平年: 2/28 の次は 3/1
	} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
		m.formTask.DueDate = tc.start
		m = pressAll(m, keySpace, keyRight)

		if got := m.pickDate.Format("2006-01-02"); got != tc.want {
			t.Errorf("%s の次の日: got=%s, want=%s", tc.start, got, tc.want)
		}
	}
}

func TestDatePickerChooseAndCancel(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = openCalendar(t, m)

	// Enter で決定（3日進めて 12/01）
	m = pressAll(m, keyRight, keyRight, keyRight, keyEnter)
	if m.picking || m.formTask.DueDate != "2026-12-01" {
		t.Fatalf("決定できていません: picking=%v due=%q", m.picking, m.formTask.DueDate)
	}
	if m.mode != modeAdd || m.formField != fieldDueDate {
		t.Fatalf("フォームは開いたまま、期限日の項目にいるはず: mode=%v field=%v", m.mode, m.formField)
	}
	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "2026-12-01") {
		t.Fatalf("選んだ日付がフォームに表示されていません")
	}

	// 開き直すと、その日付から始まる。Space でも決定できる
	m = pressAll(m, keySpace)
	if m.pickDate.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("開き直した位置: %s", m.pickDate.Format("2006-01-02"))
	}
	m = pressAll(m, keyLeft, keySpace)
	if m.picking || m.formTask.DueDate != "2026-11-30" {
		t.Fatalf("Space で決定: %q", m.formTask.DueDate)
	}

	// Esc はカレンダーだけを閉じる（日付は変わらない）
	m = pressAll(m, keySpace, keyRight, keyRight, keyEsc)
	if m.picking || m.mode != modeAdd || m.formTask.DueDate != "2026-11-30" {
		t.Fatalf("Esc: picking=%v mode=%v due=%q", m.picking, m.mode, m.formTask.DueDate)
	}
	m = pressAll(m, keyEsc)
	if m.mode != modeNormal {
		t.Fatalf("2回目の Esc でフォームが閉じるはず")
	}
}

func TestDatePickerClear(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{char("c"), keyBackspace, {Code: tea.KeyDelete}} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
		m.formTask.DueDate = "2026-12-24"
		m = pressAll(m, keySpace, key)

		if m.picking || m.formTask.DueDate != "" {
			t.Errorf("%v: 期限を消せていません: picking=%v due=%q", key, m.picking, m.formTask.DueDate)
		}
	}
}

func TestDatePickerCapturesKeys(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = openCalendar(t, m)

	before := m.formTask
	for _, k := range []string{"q", "x", "1", "p"} {
		var cmd tea.Cmd
		m, cmd = press(m, char(k))
		if isQuit(cmd) || !m.picking {
			t.Fatalf("カレンダー中に %q が効きました", k)
		}
	}
	m = pressAll(m, keyTab, keyCtrlU)

	if !m.picking || m.formField != fieldDueDate || m.formTask != before || m.pomo.state != pomoIdle {
		t.Fatalf("カレンダー中に他のキーが効きました: field=%v task=%+v", m.formField, m.formTask)
	}

	next, _ := m.Update(tea.PasteMsg{Content: "2026-01-01"})
	if next.(model).formTask != before {
		t.Fatalf("カレンダー中の貼り付けが効きました")
	}

	if _, cmd := press(m, keyCtrlC); !isQuit(cmd) {
		t.Fatalf("カレンダー中も Ctrl+C で終了できるはず")
	}
}

func TestDatePickerRendering(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
	m.formTask.DueDate = "2026-12-24"
	m = pressAll(m, keySpace)

	lines := plain(m.View().Content)
	out := strings.Join(lines, "\n")

	for _, want := range []string{
		"╭─ Due date ─", "December 2026", "Su Mo Tu We Th Fr Sa",
		"13 14 15 16 17 18 19", "20 21 22 23 24 25 26", "27 28 29 30 31",
		" 2026-12-24 ─╯",                              // いま選んでいる日付が枠の右下に出る
		"PgUp/PgDn", "t Today", "c Clear", "Esc Back", // 下部のヘルプ
		"> Due date", // 背景のフォーム
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	// ヒントは隠れて読めないので出さない
	if strings.Contains(out, "Space: calendar") {
		t.Errorf("カレンダー表示中はヒントを出さないはず")
	}

	// 中央に置かれ、箱が欠けていない
	w, h := m.width, m.height
	assertBoxAt(t, ansi.Strip(m.View().Content), (w-calendarWidth)/2, (h-calendarLines)/2, calendarWidth, calendarLines, "calendar")

	// 1日が火曜（2026年12月）の列にある。全角文字を含む行なので、表示上の列で比べる
	column := func(line, sub string) int {
		idx := strings.Index(line, sub)
		if idx < 0 {
			t.Fatalf("%q が行にありません: %q", sub, line)
		}
		return ansi.StringWidth(line[:idx])
	}
	headerRow := rowOf(lines, "Su Mo Tu")
	if got, want := column(lines[headerRow+1], " 1  2  3"), column(lines[headerRow], "Tu"); got != want {
		t.Errorf("1日が火曜の列にありません: 1日=%d列, Tu=%d列\n%s\n%s", got, want, lines[headerRow], lines[headerRow+1])
	}

	// 選んでいる日（カーソル）はハイライト、日曜は赤、土曜は青
	raw := m.View().Content
	if !strings.Contains(raw, "48;2;211;211;211") {
		t.Errorf("カーソル日がハイライトされていません")
	}
	if !strings.Contains(raw, "\x1b[31m") || !strings.Contains(raw, "\x1b[34m") {
		t.Errorf("日曜(赤)・土曜(青)の色がありません")
	}
}

func rowOf(lines []string, s string) int {
	for i, l := range lines {
		if strings.Contains(l, s) {
			return i
		}
	}
	return -1
}

// 5週の月でも6週の月でも、カレンダーの大きさは変わらない
func TestCalendarHasFixedSize(t *testing.T) {
	for _, due := range []string{"2026-02-10", "2026-08-10", "2026-11-10", "2027-05-10"} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("a"), keyTab, keyTab, keyTab)
		m.formTask.DueDate = due
		m = pressAll(m, keySpace)

		w, h := m.width, m.height
		assertBoxAt(t, ansi.Strip(m.View().Content), (w-calendarWidth)/2, (h-calendarLines)/2, calendarWidth, calendarLines, due)
	}
}

func TestDatePickerEditStartsAtExistingDate(t *testing.T) {
	tasks := sampleTasks()
	tasks[0].DueDate = "2027-03-09"
	m, _ := newTimerTestModel(t, tasks)

	m = pressAll(m, char("e"), keyTab, keyTab, keyTab, keySpace)
	if m.pickDate.Format("2006-01-02") != "2027-03-09" {
		t.Fatalf("編集時の初期位置: %s", m.pickDate.Format("2006-01-02"))
	}
	if out := strings.Join(plain(m.View().Content), "\n"); !strings.Contains(out, "March 2027") {
		t.Fatalf("その月が表示されるはず")
	}
}

func TestDatePickerSaveFlow(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"))
	m = typeText(m, "ピッカーで期限")
	m = pressAll(m, keyTab, keyTab, keyTab, keySpace)
	m = pressAll(m, keyRight, keyRight, keyRight, keyEnter) // 2026-12-01
	m, _ = press(m, keyEnter)                               // 保存

	if m.mode != modeNormal {
		t.Fatalf("保存されていません: errorMsg=%q", m.errorMsg)
	}
	added := m.tasks[len(m.tasks)-1]
	if added.Title != "ピッカーで期限" || added.DueDate != "2026-12-01" {
		t.Fatalf("追加されたタスク: %+v", added)
	}
	if saved, err := loadTasks(m.path); err != nil || saved[len(saved)-1].DueDate != "2026-12-01" {
		t.Fatalf("保存内容: %+v err=%v", saved, err)
	}
}

func TestDatePickerPastDateIsMarkedOverdue(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	m = pressAll(m, char("a"), char("x"), keyTab, keyTab, keyTab, keySpace)
	m = pressAll(m, keyUp, keyEnter) // 2026-11-21（今日より前）
	m, _ = press(m, keyEnter)

	out := strings.Join(plain(m.View().Content), "\n")
	if !strings.Contains(out, "! x") || !strings.Contains(out, "(7日超過)") || !strings.Contains(out, "1 overdue") {
		t.Fatalf("期限切れの表示:\n%s", out)
	}
}

func TestTimerRunsWhileCalendarOpen(t *testing.T) {
	m, c := newTimerTestModel(t, sampleTasks())
	m, _ = press(m, char("p"))
	m = openCalendar(t, m)

	c.advance(25 * time.Minute)
	m, _ = deliverTick(m)

	if !m.picking || taskByID(m, 1).Pomodoros != 1 {
		t.Fatalf("カレンダー中にタイマーが止まりました")
	}
}

func TestCalendarFitsTerminal(t *testing.T) {
	for _, sz := range [][2]int{{80, 15}, {81, 16}, {80, 24}, {100, 30}, {200, 60}} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m.width, m.height = sz[0], sz[1]
		m = openCalendar(t, m)

		assertFits(t, m.View().Content, sz[0], sz[1], "calendar")
		if got := len(strings.Split(m.View().Content, "\n")); got != sz[1] {
			t.Errorf("%dx%d: 画面の高さを使い切っていません: %d", sz[0], sz[1], got)
		}
		assertBoxAt(t, ansi.Strip(m.View().Content), (sz[0]-calendarWidth)/2, (sz[1]-calendarLines)/2, calendarWidth, calendarLines, "calendar")
	}
}

func TestPickerAndFormHelp(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())

	for _, w := range []int{minWidth, 80, 100, 200} {
		m.width = w
		for name, mm := range map[string]model{
			"picker": func() model { x := m; x.mode = modeAdd; x.picking = true; return x }(),
			"form":   func() model { x := m; x.mode = modeAdd; return x }(),
		} {
			help := mm.helpText()
			if ansi.StringWidth(help) > w {
				t.Errorf("幅%d %s: はみ出しています: %q", w, name, help)
			}
			if !strings.Contains(help, "Esc") {
				t.Errorf("幅%d %s: Esc の説明がありません: %q", w, name, help)
			}
		}

		x := m
		x.mode, x.picking = modeAdd, true
		if help := x.helpText(); !strings.Contains(help, "t Today") || !strings.Contains(help, "Enter") {
			t.Errorf("幅%d: ピッカーのヘルプ: %q", w, help)
		}
	}
}

// 日付のエラー入力の既存の動作は変わらない（手入力もできる）
func TestDueDateTypingStillWorks(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("a"), char("x"), keyTab, keyTab, keyTab)
	m = typeText(m, "2026-12-24")
	m, _ = press(m, keyEnter)

	if m.mode != modeNormal || m.tasks[len(m.tasks)-1].DueDate != "2026-12-24" {
		t.Fatalf("手入力で保存できるはず: mode=%v errorMsg=%q", m.mode, m.errorMsg)
	}
}
