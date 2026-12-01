package main

import (
	"fmt"
	"learning-go/task"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// 画面レイアウト（行数）
const (
	minWidth  = 80
	minHeight = 15

	headerLines  = 1         // タイトル
	detailsLines = pomoLines // 詳細パネル・タイマーパネル（枠2 + 内容4）
	footerLines  = 2         // メッセージ + キー操作ヘルプ
	columnChrome = 2         // 列の枠（見出しは枠線に埋め込む）
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	dimStyle    = lipgloss.NewStyle().Faint(true)
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	noticeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	cursorMark  = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)

	selectedRowColor = lipgloss.Color("#D3D3D3")
)

func (m model) View() tea.View {

	var content string

	switch {
	case m.width == 0:
		// 最初の WindowSizeMsg が届くまで
		content = ""

	case m.width < minWidth || m.height < minHeight:
		content = fmt.Sprintf("Terminal is too small (%dx%d).\nPlease resize to at least %dx%d.",
			m.width, m.height, minWidth, minHeight)

	// 背景を薄くしたカンバン画面の上に、ポップアップを重ねる
	case m.mode == modeAdd || m.mode == modeEdit:
		content = m.viewFormPopup()

	case m.mode == modeConfirmDelete:
		content = m.viewDeletePopup()

	case m.mode == modeSettings:
		content = m.viewSettingsPopup()

	case m.mode == modeStatusMenu:
		content = m.viewStatusMenu()

	case m.mode == modeSortMenu:
		content = m.viewSortMenu()

	default:
		content = m.viewBoard()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = m.windowTitle()
	v.Cursor = m.inputCursor()
	return v
}

// 文字を入力している間だけ、端末本来のカーソルを入力位置に置く（それ以外は非表示）。
//
// 日本語入力（IME）の変換中の文字は、端末がカーソルの位置に表示する。
// 画面に描いた疑似カーソルでは、変換中の文字が正しい位置に出ない。
func (m model) inputCursor() *tea.Cursor {

	if m.width < minWidth || m.height < minHeight {
		return nil
	}

	switch m.mode {

	case modeAdd, modeEdit:
		if m.selecting || m.picking || !m.isTextField() {
			return nil
		}

		width := min(popupMaxWidth, m.width-4)
		valueWidth := width - 4 - 2 - popupLabelW
		x, y := m.popupOrigin(width, popupLines)

		_, col := textView(m.getFormFieldValue(), m.formTail, valueWidth)

		// 枠(1) + 余白(1) + 目印(2) + 項目名の後ろ。行は 枠(1) + 空行(1) + 項目の番号
		return tea.NewCursor(x+2+2+popupLabelW+col, y+2+int(m.formField))

	case modeSettings:
		s := m.settings
		value := s.text(s.field)
		if value == nil {
			return nil
		}

		width := min(popupMaxWidth, m.width-4)
		valueWidth := width - 4 - 2 - settingsLabelW
		x, y := m.popupOrigin(width, settingsLines)

		_, col := textView(*value, s.tail, valueWidth)

		return tea.NewCursor(x+2+2+settingsLabelW+col, y+2+int(s.field))
	}

	return nil
}

// カンバン画面全体
func (m model) viewBoard() string {

	help := dimStyle.Render(m.helpText())

	lines := []string{
		m.viewHeader(),
		m.viewKanban(),
		m.viewBottom(),
		m.viewMessage(),
		ansi.Truncate(help, m.width, "…"),
	}

	return strings.Join(lines, "\n")
}

// お知らせ・エラー（1行分は常に確保して、表示が上下に揺れないようにする）
func (m model) viewMessage() string {
	switch {
	case m.errorMsg != "":
		return errorStyle.Render(ansi.Truncate(m.errorMsg, m.width, "…"))
	case m.notice != "":
		return noticeStyle.Render(ansi.Truncate(m.notice, m.width, "…"))
	}
	return ""
}

// ターミナルのタブに残り時間を出す（別のタブで作業していても見える）
func (m model) windowTitle() string {
	if !m.pomo.active() {
		return "Task Manager"
	}
	return m.pomoSummary() + " - Task Manager"
}

// アプリの現在時刻（タイマーと同じ時計。テストで差し替えられる）
func (m model) clock() time.Time {
	return m.pomo.clock()
}

func (m model) viewHeader() string {
	today := m.clock()

	overdue, soon := 0, 0
	for _, t := range m.tasks {
		switch t.Urgency(today, m.dueSoon) {
		case task.UrgencyOverdue:
			overdue++
		case task.UrgencyToday, task.UrgencySoon:
			soon++
		}
	}

	text := titleStyle.Render("Task Manager") +
		dimStyle.Render(fmt.Sprintf("  %d tasks", len(m.tasks)))

	if overdue > 0 {
		text += errorStyle.Render(fmt.Sprintf("  %d overdue", overdue))
	}
	if soon > 0 {
		text += noticeStyle.Render(fmt.Sprintf("  %d due soon", soon))
	}

	text += dimStyle.Render("  Sort: " + m.sortKey.Label())

	return ansi.Truncate(text, m.width, "…")
}

// 表示できるタスク行数（列1つあたり）
func (m model) visibleRows() int {
	rows := m.height - headerLines - detailsLines - footerLines - columnChrome
	return max(rows, 1)
}

func (m model) viewKanban() string {
	grouped := m.grouped()
	today := m.clock()

	var columns []string

	for i, status := range statuses {
		// 幅を均等に割り、端数は最後の列に足して画面幅ぴったりにする
		width := m.width / len(statuses)
		if i == len(statuses)-1 {
			width = m.width - (m.width/len(statuses))*(len(statuses)-1)
		}

		columns = append(columns, m.viewColumn(i, status, grouped[status], width, today))
	}

	// 4つのカラムを横に結合する
	return lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}

func (m model) viewColumn(index int, status task.Status, tasks []task.Task, width int, today time.Time) string {

	inner := width - 4 // 枠(2) + 余白(2)
	rows := m.visibleRows()

	// 選択中の列だけスクロール位置を反映する
	start := 0
	if index == m.column {
		start = m.scroll
	}
	end := min(start+rows, len(tasks))

	var lines []string
	for i := start; i < end; i++ {
		selected := m.column == index && m.cursor == i
		lines = append(lines, renderRow(tasks[i], inner, selected, today, m.dueSoon))
	}

	// ステータス名と件数は枠線に埋め込む。選択中の列は枠線に色を付け、
	// 右下に「何件中の何件目か」を出す（lazygit と同じ）
	opts := boxOptions{title: fmt.Sprintf("%s (%d)", status, len(tasks))}
	if m.column == index {
		opts.color = popupBorderColor
		if len(tasks) > 0 {
			opts.footer = fmt.Sprintf("%d of %d", m.cursor+1, len(tasks))
		}
	}

	return renderBox(lines, width, rows+columnChrome, opts)
}

// 1タスク分の行
// タイトルを切り詰めてでも期限の表示を出すときに、タイトルに最低限残す幅
const minTitleWithBadge = 8

func renderRow(t task.Task, width int, selected bool, today time.Time, soonDays int) string {

	base := lipgloss.NewStyle()
	if selected {
		base = base.
			Background(selectedRowColor).
			Foreground(lipgloss.Color("0"))
	}

	// 期限が近いタスクの強調：目印・タイトル・期限の表示を、緊急度の色にする。
	// 選択中の行は灰色の背景に黄色が読みにくいので、期限切れ（赤）以外は黒の太字にする。
	urgency := t.Urgency(today, soonDays)

	mark := urgencyMark(urgency)
	markStyle := base
	titleStyle := base
	badgeStyle := base

	if urgency != task.UrgencyNone {
		strong := urgencyStyle(urgency)
		if selected {
			if urgency != task.UrgencyOverdue {
				strong = base.Bold(true)
			} else {
				strong = base.Foreground(urgencyColor(urgency)).Bold(true)
			}
		}

		markStyle = strong
		badgeStyle = strong
		if !selected {
			titleStyle = strong
		}
		if selected {
			markStyle = markStyle.Background(selectedRowColor)
			badgeStyle = badgeStyle.Background(selectedRowColor)
		}
	}

	// 重要度（色付き）
	tag := "[" + string(t.Priority) + "]"
	tagStyle := priorityStyle(t.Priority)
	if selected {
		tagStyle = tagStyle.Background(selectedRowColor)
	}

	titleWidth := max(width-ansi.StringWidth(mark)-1-ansi.StringWidth(tag), 1)

	// 幅に余裕があるときだけ、期限までの日数も行に出す（長い表示 → 短い表示の順に試す）
	badge := ""
	if days, ok := t.DaysLeft(today); ok && urgency != task.UrgencyNone {
		for _, text := range []string{dueLabel(days), dueBadge(days)} {
			if titleWidth-ansi.StringWidth(text)-1 >= minTitleWithBadge {
				badge = text
				break
			}
		}
	}
	if badge != "" {
		titleWidth -= ansi.StringWidth(badge) + 1
	}

	// タイトルは残りの幅に収める（全角文字も幅を考慮して切り詰める）
	title := ansi.Truncate(t.Title, titleWidth, "…")
	padding := strings.Repeat(" ", max(titleWidth-ansi.StringWidth(title), 0))

	row := markStyle.Render(mark) + titleStyle.Render(title+padding) + base.Render(" ")
	if badge != "" {
		row += badgeStyle.Render(badge) + base.Render(" ")
	}

	return row + tagStyle.Render(tag)
}

func priorityStyle(p task.Priority) lipgloss.Style {
	switch p {
	case task.PriorityHigh:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	case task.PriorityMedium:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	case task.PriorityLow:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	}
	return lipgloss.NewStyle()
}

// 詳細パネル（左）とタイマーパネル（右）を横に並べた下段
func (m model) viewBottom() string {
	detailsWidth := m.width - pomoWidth

	return lipgloss.JoinHorizontal(lipgloss.Top,
		m.viewTaskDetails(detailsWidth),
		m.viewPomodoro(pomoWidth),
	)
}

func (m model) viewTaskDetails(width int) string {

	lines := []string{"No task selected", "", "", ""}

	if t, ok := m.selectedTask(); ok {
		today := m.clock()

		// 期限と、期限までの日数（「あと2日」など。緊急度の色が付く）
		due := "-"
		if t.DueDate != "" {
			due = t.DueDate
		}
		if days, ok := t.DaysLeft(today); ok {
			due += " (" + urgencyStyle(t.Urgency(today, m.dueSoon)).Render(dueLabel(days)) + ")"
		}

		memo := "-"
		if t.Memo != "" {
			memo = t.Memo
		}

		lines = []string{
			"Title : " + t.Title,
			fmt.Sprintf("Info  : %s / Priority %s / Pomodoro %d", t.Status, t.Priority, t.Pomodoros),
			"Due   : " + due,
			"Memo  : " + memo,
		}
	}

	// 右のタイマーパネルと高さを揃える
	return renderBox(lines, width, pomoLines, boxOptions{title: "Details"})
}
