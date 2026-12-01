package main

import (
	"learning-go/task"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// ---- 補助 ----

var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// 文字列に含まれる SGR（色・装飾）の番号の集合
func sgrCodes(s string) map[string]bool {
	codes := map[string]bool{}
	for _, m := range sgrPattern.FindAllStringSubmatch(s, -1) {
		for _, c := range strings.Split(m[1], ";") {
			codes[c] = true
		}
	}
	return codes
}

// title を含む行（生の文字列）
func rawLineWith(t *testing.T, raw, title string) string {
	t.Helper()
	for _, l := range strings.Split(raw, "\n") {
		if strings.Contains(ansi.Strip(l), title) {
			return l
		}
	}
	t.Fatalf("%q を含む行がありません:\n%s", title, ansi.Strip(raw))
	return ""
}

// 時計は 2026-11-28。優先度は全て「中」（緑）にして、重要度の色（高=赤・低=黄）と
// 期限の色（期限切れ=赤・近い=黄）が混ざらないようにする。
func urgencyTasks() []task.Task {
	mk := func(id int, title, due string) task.Task {
		return task.Task{ID: id, Title: title, Status: task.StatusTodo, Priority: task.PriorityMedium, DueDate: due}
	}
	return []task.Task{
		mk(1, "late", "2026-11-25"),
		mk(2, "today", "2026-11-28"),
		mk(3, "near", "2026-11-30"),
		mk(4, "edge", "2026-12-01"), // ちょうど3日後
		mk(5, "far", "2026-12-02"),  // 4日後
		mk(6, "nodue", ""),
	}
}

func urgencyModel(t *testing.T, width int) model {
	t.Helper()
	m, _ := newTimerTestModel(t, urgencyTasks())
	m.width, m.height = width, 24
	m.dueSoon = 3
	m.adjustScroll()
	return m
}

// ---- 表示の文言 ----

func TestDueLabelAndBadge(t *testing.T) {
	tests := []struct {
		days         int
		label, badge string
	}{
		{-3, "3日超過", "-3日"},
		{-1, "1日超過", "-1日"},
		{0, "今日まで", "今日"},
		{1, "あと1日", "1日"},
		{2, "あと2日", "2日"},
		{30, "あと30日", "30日"},
		{150, "あと150日", "99日"},   // 短い表示は2桁まで
		{-150, "150日超過", "-99日"}, // 長い表示は省略しない
	}

	for _, tt := range tests {
		if got := dueLabel(tt.days); got != tt.label {
			t.Errorf("dueLabel(%d)=%q, want=%q", tt.days, got, tt.label)
		}
		if got := dueBadge(tt.days); got != tt.badge {
			t.Errorf("dueBadge(%d)=%q, want=%q", tt.days, got, tt.badge)
		}
		if w := ansi.StringWidth(dueBadge(tt.days)); w > 5 {
			t.Errorf("dueBadge(%d) が長すぎます: %d", tt.days, w)
		}
	}
}

// ---- 列の中の目印 ----

func TestRowMarkersByUrgency(t *testing.T) {
	m := urgencyModel(t, 100)
	lines := plain(m.View().Content)

	want := map[string]string{
		"late":  "│ ! late",  // 期限切れ
		"today": "│ ! today", // 今日
		"near":  "│ * near",  // 近い
		"edge":  "│ * edge",  // ちょうど3日後も近い
		"far":   "│   far",   // 4日後は強調しない
		"nodue": "│   nodue", // 期限なし
	}

	for title, prefix := range want {
		row := lines[rowOf(lines, title)]
		if !strings.Contains(row, prefix) {
			t.Errorf("%s: 目印が違います: %q (want %q)", title, row, prefix)
		}
	}
}

func TestCompletedTasksAreNotHighlighted(t *testing.T) {
	tasks := []task.Task{
		{ID: 1, Title: "done-old", Status: task.StatusCompleted, Priority: task.PriorityMedium, DueDate: "2026-11-01"},
		{ID: 2, Title: "done-today", Status: task.StatusCompleted, Priority: task.PriorityMedium, DueDate: "2026-11-28"},
	}
	m, _ := newTimerTestModel(t, tasks)
	m.dueSoon = 3

	out := strings.Join(plain(m.View().Content), "\n")
	if strings.Contains(out, "! done") || strings.Contains(out, "* done") {
		t.Errorf("完了済みは強調しないはず:\n%s", out)
	}
	if strings.Contains(out, "overdue") || strings.Contains(out, "due soon") {
		t.Errorf("完了済みはヘッダーの件数に入れないはず:\n%s", out)
	}

	// 詳細にも日数は出さない
	if d := ansi.Strip(m.viewTaskDetails(60)); strings.Contains(d, "超過") || strings.Contains(d, "あと") {
		t.Errorf("完了済みの詳細に日数が出ています:\n%s", d)
	}
}

// ---- 色 ----

func TestRowColorsByUrgency(t *testing.T) {
	m := urgencyModel(t, 100)
	m = pressAll(m, keyDown, keyDown, keyDown, keyDown, keyDown, keyDown) // 選択を最後の行（nodue）へ
	kanban := m.viewKanban()

	type expect struct {
		red, yellow, bold bool
	}
	want := map[string]expect{
		"late":  {red: true, bold: true},
		"today": {yellow: true, bold: true},
		"near":  {yellow: true},
		"edge":  {yellow: true},
		"far":   {},
		"nodue": {}, // 選択中の行（背景だけ）
	}

	for title, e := range want {
		line := rawLineWith(t, kanban, title)
		codes := sgrCodes(line)

		if title == "nodue" {
			continue // 選択行は別のテストで確認
		}
		if codes["31"] != e.red || codes["33"] != e.yellow || codes["1"] != e.bold {
			t.Errorf("%s: 赤=%v 黄=%v 太字=%v (want 赤=%v 黄=%v 太字=%v)\n%q",
				title, codes["31"], codes["33"], codes["1"], e.red, e.yellow, e.bold, line)
		}
	}
}

// 選択中の行は灰色の背景なので、黄色は読みにくい。黒の太字にする（期限切れの赤はそのまま）。
func TestSelectedRowKeepsUrgencyReadable(t *testing.T) {
	const highlight = "48;2;211;211;211"

	cases := []struct {
		downs int
		title string
		red   bool
	}{
		{0, "late", true},
		{1, "today", false},
		{2, "near", false},
	}

	for _, tc := range cases {
		m := urgencyModel(t, 100)
		for i := 0; i < tc.downs; i++ {
			m, _ = press(m, keyDown)
		}

		line := rawLineWith(t, m.viewKanban(), tc.title)
		codes := sgrCodes(line)

		if !strings.Contains(line, highlight) {
			t.Errorf("%s: 選択行の背景がありません", tc.title)
		}
		if codes["33"] {
			t.Errorf("%s: 選択行に黄色が使われています（読みにくい）", tc.title)
		}
		if codes["31"] != tc.red {
			t.Errorf("%s: 赤=%v, want=%v", tc.title, codes["31"], tc.red)
		}
		if !codes["1"] {
			t.Errorf("%s: 選択行の強調（太字）がありません", tc.title)
		}
		// 目印は選択行でも出る
		if mark := urgencyMark(task.Task{DueDate: "x"}.Urgency(time.Now(), 3)); mark != "  " {
			t.Errorf("不正な日付は強調しないはず")
		}
		if !strings.Contains(ansi.Strip(line), "│ "+strings.TrimSpace(urgencyMark(urgencyOf(t, m, tc.title)))+" "+tc.title) {
			t.Errorf("%s: 選択行にも目印が出るはず: %q", tc.title, ansi.Strip(line))
		}
	}
}

func urgencyOf(t *testing.T, m model, title string) task.Urgency {
	t.Helper()
	for _, tk := range m.tasks {
		if tk.Title == title {
			return tk.Urgency(m.clock(), m.dueSoon)
		}
	}
	t.Fatalf("%q がありません", title)
	return task.UrgencyNone
}

// ---- 期限までの日数を行に出すか（幅に応じて） ----

func TestBadgeAppearsOnlyWhenThereIsRoom(t *testing.T) {
	// 列の部分（ヘッダー・詳細・タイマーを除く）だけを見る
	columns := func(m model) string { return ansi.Strip(m.viewKanban()) }

	// 80列: タイトルを守るため、日数は出さない（目印と色だけ）
	narrow := columns(urgencyModel(t, 80))
	for _, s := range []string{"日"} {
		if strings.Contains(narrow, s) {
			t.Errorf("狭い幅では行に日数を出さないはず:\n%s", narrow)
		}
	}

	// 100列: 短い表示
	mid := columns(urgencyModel(t, 100))
	for _, want := range []string{"-3日", "今日", "2日", "3日"} {
		if !strings.Contains(mid, want) {
			t.Errorf("100列: %q がありません:\n%s", want, mid)
		}
	}
	if strings.Contains(mid, "あと") || strings.Contains(mid, "超過") {
		t.Errorf("100列では短い表示のはず:\n%s", mid)
	}

	// 120列以上: 長い表示
	wide := columns(urgencyModel(t, 130))
	for _, want := range []string{"3日超過", "今日まで", "あと2日", "あと3日"} {
		if !strings.Contains(wide, want) {
			t.Errorf("130列: %q がありません:\n%s", want, wide)
		}
	}

	// 強調しない行には出ない
	for _, title := range []string{"far", "nodue"} {
		line := rawLineWith(t, urgencyModel(t, 130).viewKanban(), title)
		if strings.Contains(ansi.Strip(line), "日") {
			t.Errorf("%s には日数を出さないはず: %q", title, ansi.Strip(line))
		}
	}
}

// 行の幅はどの幅でもぴったり揃う。日数は、タイトルに minTitleWithBadge 桁以上残るときだけ
// 出し、長い表示（あと2日）→ 短い表示（2日）の順に試す。
func TestRowWidthAndBadgeRule(t *testing.T) {
	today := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	long := "とても長い日本語のタイトルがここに入ります"

	for _, due := range []string{"2026-11-20", "2026-11-28", "2026-11-30", "2026-12-20", ""} {
		for _, selected := range []bool{false, true} {
			for w := 8; w <= 70; w++ {
				tk := task.Task{Title: long, Status: task.StatusTodo, Priority: task.PriorityHigh, DueDate: due}
				row := ansi.Strip(renderRow(tk, w, selected, today, 3))

				if got := ansi.StringWidth(row); got != w {
					t.Fatalf("due=%q 幅%d: 行の幅=%d (%q)", due, w, got, row)
				}

				// 仕様どおりに、出すはずの表示を求める
				want := ""
				days, hasDays := tk.DaysLeft(today)
				if hasDays && tk.Urgency(today, 3) != task.UrgencyNone {
					titleRoom := w - 2 - 1 - ansi.StringWidth("[高]")
					for _, text := range []string{dueLabel(days), dueBadge(days)} {
						if titleRoom-ansi.StringWidth(text)-1 >= minTitleWithBadge {
							want = text
							break
						}
					}
				}

				found := ""
				for _, text := range []string{dueLabel(days), dueBadge(days)} {
					if hasDays && strings.Contains(row, " "+text+" [高]") {
						found = text
						break
					}
				}

				if found != want {
					t.Fatalf("due=%q 幅%d: 日数の表示 got=%q, want=%q (%q)", due, w, found, want, row)
				}

				// 出したときは、その手前のタイトル欄に十分な幅がある
				if found != "" {
					idx := strings.LastIndex(row, " "+found+" [高]")
					if titleCols := ansi.StringWidth(row[:idx]) - 2; titleCols < minTitleWithBadge {
						t.Fatalf("due=%q 幅%d: タイトル欄が狭すぎます (%d): %q", due, w, titleCols, row)
					}
				}
			}
		}
	}
}

// ---- 詳細パネル ----

func TestDetailsShowDaysLeft(t *testing.T) {
	m := urgencyModel(t, 100)

	cases := []struct {
		downs  int
		want   string
		red    bool
		yellow bool
	}{
		{0, "Due   : 2026-11-25 (3日超過)", true, false},
		{1, "Due   : 2026-11-28 (今日まで)", false, true},
		{2, "Due   : 2026-11-30 (あと2日)", false, true},
		{4, "Due   : 2026-12-02 (あと4日)", false, false}, // 近くないので色は付かない
		{5, "Due   : -", false, false},
	}

	for _, tc := range cases {
		x := m
		for i := 0; i < tc.downs; i++ {
			x, _ = press(x, keyDown)
		}

		raw := x.viewTaskDetails(60)
		if got := ansi.Strip(raw); !strings.Contains(got, tc.want) {
			t.Errorf("%q が詳細にありません:\n%s", tc.want, got)
		}

		line := rawLineWith(t, raw, "Due")
		codes := sgrCodes(line)
		if codes["31"] != tc.red || codes["33"] != tc.yellow {
			t.Errorf("%s: 赤=%v 黄=%v (want 赤=%v 黄=%v)", tc.want, codes["31"], codes["33"], tc.red, tc.yellow)
		}
	}
}

func TestDetailsFitWithHugeOverdue(t *testing.T) {
	tasks := []task.Task{{ID: 1, Title: "old", Status: task.StatusTodo, Priority: task.PriorityLow, DueDate: "1999-01-01", Pomodoros: 123}}
	m, _ := newTimerTestModel(t, tasks)

	for _, w := range []int{30, 46, 80} {
		for _, l := range plain(m.viewTaskDetails(w)) {
			if ansi.StringWidth(l) != w {
				t.Fatalf("幅%d: 詳細の行の幅=%d (%q)", w, ansi.StringWidth(l), l)
			}
		}
	}
	if out := strings.Join(plain(m.viewTaskDetails(60)), "\n"); !strings.Contains(out, "日超過)") {
		t.Errorf("期限が大きく過ぎていても表示されるはず:\n%s", out)
	}
}

// ---- ヘッダーの件数 ----

func TestHeaderCountsOverdueAndSoon(t *testing.T) {
	m := urgencyModel(t, 100)

	header := plain(m.View().Content)[0]
	for _, want := range []string{"6 tasks", "1 overdue", "3 due soon", "Sort: Manual"} {
		// 「近い」は 今日(1) + 明日以降3日以内(soon, edge) = 3
		if !strings.Contains(header, want) {
			t.Errorf("%q がヘッダーにありません: %q", want, header)
		}
	}

	// 該当が無ければ出さない
	empty, _ := newTimerTestModel(t, []task.Task{{ID: 1, Title: "x", Status: task.StatusTodo, Priority: task.PriorityLow}})
	if h := plain(empty.View().Content)[0]; strings.Contains(h, "overdue") || strings.Contains(h, "due soon") {
		t.Errorf("該当が無いのに件数が出ています: %q", h)
	}
}

func TestDueSoonThresholdChangesHighlight(t *testing.T) {
	for _, tc := range []struct {
		days       int
		wantMarked []string
		wantPlain  []string
	}{
		{0, []string{"late", "today"}, []string{"near", "edge", "far"}},
		{1, []string{"late", "today"}, []string{"near", "edge", "far"}}, // 明日の期限のタスクが無い
		{2, []string{"late", "today", "near"}, []string{"edge", "far"}},
		{3, []string{"late", "today", "near", "edge"}, []string{"far"}},
		{4, []string{"late", "today", "near", "edge", "far"}, nil},
		{30, []string{"late", "today", "near", "edge", "far"}, nil},
	} {
		m := urgencyModel(t, 100)
		m.dueSoon = tc.days
		lines := plain(m.View().Content)

		for _, title := range tc.wantMarked {
			if row := lines[rowOf(lines, title)]; !strings.Contains(row, "! "+title) && !strings.Contains(row, "* "+title) {
				t.Errorf("近い=%d日: %s が強調されていません: %q", tc.days, title, row)
			}
		}
		for _, title := range tc.wantPlain {
			if row := lines[rowOf(lines, title)]; strings.Contains(row, "! "+title) || strings.Contains(row, "* "+title) {
				t.Errorf("近い=%d日: %s が強調されています: %q", tc.days, title, row)
			}
		}
	}
}

// 日付が変わると、強調も変わる（時計はタイマーと同じものを使う）
func TestHighlightFollowsTheClock(t *testing.T) {
	m, c := newTimerTestModel(t, urgencyTasks())
	m.dueSoon = 3

	h := func() string { return plain(m.View().Content)[0] }

	if !strings.Contains(h(), "1 overdue") || !strings.Contains(h(), "3 due soon") {
		t.Fatalf("前提: %q", h())
	}

	c.advance(24 * time.Hour) // 11/29: 11/28 の today も期限切れに、11/30・12/01 は近いまま
	if got := h(); !strings.Contains(got, "2 overdue") || !strings.Contains(got, "3 due soon") {
		t.Errorf("1日後: %q", got)
	}

	c.advance(5 * 24 * time.Hour) // 12/04: 全て期限切れ（期限なしを除く）
	if got := h(); !strings.Contains(got, "5 overdue") || strings.Contains(got, "due soon") {
		t.Errorf("6日後: %q", got)
	}
}

// ---- 設定画面から変える ----

func TestDueSoonSetting(t *testing.T) {
	m := urgencyModel(t, 100)
	m.settingsPath = filepath.Join(t.TempDir(), "settings.json")

	// 設定画面の最後の項目まで移動して、日数を 1 にする
	m = pressAll(m, char("t"))
	m = pressAll(m, tabs(int(setSoon))...)
	if m.settings.field != setSoon || m.settings.soon != "3" {
		t.Fatalf("field=%v soon=%q", m.settings.field, m.settings.soon)
	}
	m = pressAll(m, keyCtrlU)
	m = typeText(m, "1")
	m, _ = press(m, keyEnter)

	if m.mode != modeNormal || m.dueSoon != 1 || m.pomo.cfg.dueSoonDays != 1 {
		t.Fatalf("反映されていません: mode=%v dueSoon=%d errorMsg=%q", m.mode, m.dueSoon, m.errorMsg)
	}

	// 画面にも反映（3日以内 → 1日以内。明日の期限のタスクが無いので今日までだけ）
	out := strings.Join(plain(m.View().Content), "\n")
	if strings.Contains(out, "* near") || strings.Contains(out, "* edge") || !strings.Contains(out, "! today") {
		t.Errorf("強調の範囲が変わっていません:\n%s", out)
	}

	// 保存される
	got, err := loadPomoConfig(m.settingsPath, defaultPomoConfig())
	if err != nil || got.dueSoonDays != 1 {
		t.Fatalf("保存された設定: %+v err=%v", got, err)
	}
}

func TestDueSoonSettingValidation(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"-1", "Due soon: must be between 0 and 30"},
		{"31", "Due soon: must be between 0 and 30"},
		{"abc", "Due soon: must be a whole number"},
		{"2.5", "Due soon: must be a whole number"},
		{"", "Due soon: must be a whole number"},
	} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("t"))
		m.settings.soon = tc.input
		m.settings.field = setFocus
		before := m.dueSoon

		m, _ = press(m, keyEnter)

		if m.mode != modeSettings || m.errorMsg != tc.want || m.settings.field != setSoon || m.dueSoon != before {
			t.Errorf("%q: mode=%v errorMsg=%q field=%v", tc.input, m.mode, m.errorMsg, m.settings.field)
		}
	}

	// 0 と 30 は有効
	for _, ok := range []string{"0", "30", " 7 "} {
		m, _ := newTimerTestModel(t, sampleTasks())
		m = pressAll(m, char("t"))
		m.settings.soon = ok
		m, _ = press(m, keyEnter)
		if m.mode != modeNormal {
			t.Errorf("%q は有効のはず: errorMsg=%q", ok, m.errorMsg)
		}
	}
}

func TestDueSoonStaysOnWhenSettingsCancelled(t *testing.T) {
	m := urgencyModel(t, 100)
	m = pressAll(m, char("t"))
	m = pressAll(m, tabs(int(setSoon))...)
	m = pressAll(m, keyCtrlU)
	m = typeText(m, "0")
	m = pressAll(m, keyEsc)

	if m.dueSoon != 3 {
		t.Fatalf("キャンセルで変わりました: %d", m.dueSoon)
	}
}

// ---- 設定ファイル・起動オプション ----

func TestDueSoonAndSortPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	cfg := defaultPomoConfig()
	cfg.dueSoonDays = 7
	cfg.sort = task.SortPriority
	if err := savePomoConfig(path, cfg); err != nil {
		t.Fatal(err)
	}

	got, err := loadPomoConfig(path, defaultPomoConfig())
	if err != nil || got != cfg {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestLoadConfigDueSoonAndSortEdgeCases(t *testing.T) {
	dir := t.TempDir()
	write := func(content string) string {
		p := filepath.Join(dir, "s.json")
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	base := defaultPomoConfig()
	base.dueSoonDays = 5
	base.sort = task.SortTitle

	// 書かれていなければ、既存の値のまま（以前の版の設定ファイルを読める）
	got, err := loadPomoConfig(write(`{"focus": "40m"}`), base)
	if err != nil || got.dueSoonDays != 5 || got.sort != task.SortTitle {
		t.Errorf("書かれていない項目は base のまま: %+v err=%v", got, err)
	}

	// sort が空文字なら「指定なし」
	got, err = loadPomoConfig(write(`{"sort": ""}`), base)
	if err != nil || got.sort != task.SortTitle {
		t.Errorf("空の sort は base のまま: %+v err=%v", got, err)
	}

	// 大文字小文字・前後の空白は無視
	got, err = loadPomoConfig(write(`{"sort": " Due "}`), base)
	if err != nil || got.sort != task.SortDue {
		t.Errorf("sort の表記ゆれ: %+v err=%v", got, err)
	}

	// 不正な値はエラー
	for _, bad := range []string{`{"sort": "nope"}`, `{"due_soon_days": -1}`, `{"due_soon_days": 31}`} {
		if _, err := loadPomoConfig(write(bad), base); err == nil || !strings.Contains(err.Error(), "invalid setting") {
			t.Errorf("%s: err=%v", bad, err)
		}
	}
}

func TestBuildConfigDueSoonAndSortFlags(t *testing.T) {
	saved := defaultPomoConfig()
	saved.dueSoonDays = 7
	saved.sort = task.SortTitle

	flags := defaultPomoConfig()
	flags.dueSoonDays = 1
	flags.sort = task.SortDue

	// 指定しなければ保存済みの値
	if got := buildConfig(saved, flags, map[string]bool{}); got.dueSoonDays != 7 || got.sort != task.SortTitle {
		t.Errorf("保存済みの設定が使われるはず: %+v", got)
	}
	// 指定した項目だけ上書き
	got := buildConfig(saved, flags, map[string]bool{"due-soon": true})
	if got.dueSoonDays != 1 || got.sort != task.SortTitle {
		t.Errorf("-due-soon だけ上書き: %+v", got)
	}
	got = buildConfig(saved, flags, map[string]bool{"sort": true})
	if got.dueSoonDays != 7 || got.sort != task.SortDue {
		t.Errorf("-sort だけ上書き: %+v", got)
	}
}

func TestPomoConfigValidateDueSoonAndSort(t *testing.T) {
	for _, mutate := range []func(*pomoConfig){
		func(c *pomoConfig) { c.dueSoonDays = -1 },
		func(c *pomoConfig) { c.dueSoonDays = maxDueSoon + 1 },
		func(c *pomoConfig) { c.sort = "nope" },
		func(c *pomoConfig) { c.sort = "" },
	} {
		cfg := defaultPomoConfig()
		mutate(&cfg)
		if cfg.validate() == nil {
			t.Errorf("エラーを期待しました: %+v", cfg)
		}
	}

	cfg := defaultPomoConfig()
	cfg.dueSoonDays = 0
	if err := cfg.validate(); err != nil {
		t.Errorf("0日は有効: %v", err)
	}
	cfg.dueSoonDays = maxDueSoon
	if err := cfg.validate(); err != nil {
		t.Errorf("上限ちょうどは有効: %v", err)
	}
}

func TestParseDueSoon(t *testing.T) {
	for in, want := range map[string]int{"0": 0, "3": 3, " 30 ": 30} {
		if got, err := parseDueSoon(in); err != nil || got != want {
			t.Errorf("%q: got=%d err=%v", in, got, err)
		}
	}
	for _, in := range []string{"", "-1", "31", "x", "2.5", "1e1"} {
		if _, err := parseDueSoon(in); err == nil {
			t.Errorf("%q: エラーを期待しました", in)
		}
	}
}

func TestSettingsPopupShowsDueSoon(t *testing.T) {
	m, _ := newTimerTestModel(t, sampleTasks())
	m = pressAll(m, char("t"))

	out := strings.Join(plain(m.View().Content), "\n")
	for _, want := range []string{"╭─ Settings ─", "Due soon    3"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が表示されていません:\n%s", want, out)
		}
	}

	x, y, w, h := settingsBox(m.width, m.height)
	assertBoxAt(t, ansi.Strip(m.View().Content), x, y, w, h, "settings")
}
