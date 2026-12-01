package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"learning-go/task"
)

// ポップアップの大きさ
const (
	popupMaxWidth  = 64 // 枠を含む
	popupLines     = 10 // 枠2 + 内容8（空行・入力5項目・空行・メッセージ）
	popupLabelW    = 9  // タスクフォームの項目名の幅（"Priority " など）
	settingsLabelW = 12 // 設定画面の項目名の幅（"Short break " など）

	settingsLines = 12 // 枠2 + 内容10（空行・7項目・空行・メッセージ）

	deleteMaxWidth = 52
	deleteLines    = 9 // 枠2 + 内容7

	menuWidth = 22

	statusMenuWidth = 34
	statusMenuLines = 8 // 枠2 + タスク名・空行・選択肢4

	sortMenuWidth = 46
	sortMenuLines = 8 // 枠2 + 説明・空行・選択肢4
)

var (
	popupBorderColor = lipgloss.Color("6") // シアン（選択中の列と同じ）
	deleteColor      = lipgloss.Color("1") // 赤（削除は注意を引く色）
)

// ---- キー操作ヘルプ ----

// variants のうち、端末の幅に収まる最初のもの（無ければ最後のもの）を選ぶ。
func pickHelp(width int, variants ...string) string {
	for _, v := range variants {
		if ansi.StringWidth(v) <= width {
			return v
		}
	}
	return variants[len(variants)-1]
}

// 現在のモードに合ったキー操作ヘルプ
func (m model) helpText() string {
	switch m.mode {
	case modeConfirmDelete:
		return "y Delete  n/Esc Cancel"
	case modeSettings:
		return m.settingsHelp()
	case modeStatusMenu, modeSortMenu:
		return "↑/↓ Select  1-4 Choose  Enter/Space Pick  Esc Back"
	case modeAdd, modeEdit:
		if m.selecting {
			return "↑/↓ Select  1-4 Choose  Enter/Space Pick  Esc Back"
		}
		if m.picking {
			return pickHelp(m.width,
				"←→↑↓ Day/Week  PgUp/PgDn [ ] Month  t Today  c Clear  Enter/Space Pick  Esc Back",
				"←→↑↓ Move  [ ] Month  t Today  c Clear  Enter Pick  Esc Back",
			)
		}
		return m.formHelp()
	}
	return m.boardHelp()
}

func (m model) boardHelp() string {
	return pickHelp(m.width,
		"←→↑↓ Select  Space Status  H/L Shift  a Add  e Edit  d Del  o Sort  p Timer  x Reset  s Skip  t Config  q Quit",
		"←→↑↓ Move  H/L Shift  a Add  e Edit  d Del  Space Status  o Sort  p Timer  t Config  q Quit",
		"←→↑↓ Move  a Add  e Edit  d Del  Space Status  o Sort  p Timer  t Config  q Quit",
	)
}

func (m model) formHelp() string {
	return pickHelp(m.width,
		"Tab/↓ Next  Shift+Tab/↑ Prev  ←/→ Move/Change  Home/End  Space Pick  Ctrl+U Clear  Enter Save  Esc Cancel",
		"Tab/↓ Next  Shift+Tab/↑ Prev  ←/→ Move  Space Pick  Enter Save  Esc Cancel",
		"Tab Next  ←/→ Move  Space Pick  Enter Save  Esc Cancel",
	)
}

func (m model) settingsHelp() string {
	return pickHelp(m.width,
		"Tab/↓ Next  Shift+Tab/↑ Prev  ←/→ Move/Toggle  Home/End  Ctrl+U Clear  Enter Save  Esc Cancel",
		"Tab Next  ←/→ Move/Toggle  Enter Save  Esc Cancel",
	)
}

// ---- 重ね合わせ ----

// 画面上の位置を決めた表示物
type layer struct {
	content string
	x, y    int
}

// 幅 w・高さ h の表示物を画面の中央に置いたときの、左上の位置
func (m model) popupOrigin(w, h int) (x, y int) {
	return max((m.width-w)/2, 0), max((m.height-h)/2, 0)
}

// 画面の中央に置く
func (m model) centered(content string) layer {
	w := lipgloss.Width(content)
	h := strings.Count(content, "\n") + 1

	x, y := m.popupOrigin(w, h)

	return layer{content: content, x: x, y: y}
}

// 背景を薄くして、その上に layers を順に重ねた全画面を返す
func (m model) compose(background string, layers ...layer) string {

	items := []*lipgloss.Layer{lipgloss.NewLayer(dim(background))}
	for i, l := range layers {
		items = append(items, lipgloss.NewLayer(l.content).X(l.x).Y(l.y).Z(i+1))
	}

	canvas := lipgloss.NewCanvas(m.width, m.height)
	canvas.Compose(lipgloss.NewCompositor(items...))

	return canvas.Render()
}

// ポップアップの背景に使うカンバン画面。入力エラーはポップアップ内に出すので、
// 背景側では消しておく（集中完了のお知らせなどは背景の下部に見える）。
func (m model) popupBackground() string {
	bg := m
	bg.errorMsg = ""
	return bg.viewBoard()
}

// ---- タスクの追加・編集 ----

func (m model) viewFormPopup() string {

	title := "Add Task"
	if m.mode == modeEdit {
		title = "Edit Task"
	}

	width := min(popupMaxWidth, m.width-4)
	inner := width - 4

	content := []string{
		"",
		m.popupField(fieldTitle, "Title", inner),
		m.popupField(fieldStatus, "Status", inner),
		m.popupField(fieldPriority, "Priority", inner),
		m.popupField(fieldDueDate, "Due date", inner),
		m.popupField(fieldMemo, "Memo", inner),
		"",
		m.popupMessage(),
	}

	form := m.centered(renderBox(content, width, popupLines, boxOptions{title: title, color: popupBorderColor}))
	layers := []layer{form}

	if m.selecting {
		layers = append(layers, m.menuLayer(form))
	}
	if m.picking {
		layers = append(layers, m.calendarLayer())
	}

	return m.compose(m.popupBackground(), layers...)
}

// 項目の行（選択中の項目は色付きの目印を付ける）
func fieldRow(focused bool, name string, labelWidth int, value string) string {

	marker := "  "
	nameStyle := dimStyle
	if focused {
		marker = cursorMark.Render("> ")
		nameStyle = cursorMark
	}

	padded := name + strings.Repeat(" ", max(labelWidth-ansi.StringWidth(name), 0))

	return marker + nameStyle.Render(padded) + value
}

func (m model) popupField(field formField, name string, inner int) string {
	focused := m.formField == field
	valueWidth := inner - 2 - popupLabelW

	return fieldRow(focused, name, popupLabelW, m.popupValue(field, focused, valueWidth))
}

// 文字入力項目の表示。選択中は、長い場合でもカーソルの周りが見える範囲を表示する。
//
// カーソルは、ここでは描かない。端末本来のカーソルを入力位置に置く（View の Cursor）。
// 日本語入力（IME）の変換中の文字は、端末がそのカーソルの位置に表示するため。
func textValue(value string, tail int, placeholder string, focused bool, width int) string {

	if !focused {
		if value == "" {
			return dimStyle.Render(placeholder)
		}
		return ansi.Truncate(value, width, "…")
	}

	visible, _ := textView(value, tail, width)
	return visible
}

func (m model) popupValue(field formField, focused bool, width int) string {

	switch field {

	// 選択項目：選択中は < > で囲んで、←/→ で変えられることを示す
	case fieldStatus:
		text := string(m.formTask.Status)
		if focused {
			return "< " + text + " >"
		}
		return text

	case fieldPriority:
		text := string(m.formTask.Priority)
		if focused {
			text = "< " + text + " >"
		}
		return priorityStyle(m.formTask.Priority).Render(text)

	case fieldDueDate:
		return textValue(m.formTask.DueDate, m.formTail, "YYYY-MM-DD", focused, width)

	case fieldMemo:
		return textValue(m.formTask.Memo, m.formTail, "(optional)", focused, width)
	}

	return textValue(m.formTask.Title, m.formTail, "(required)", focused, width)
}

// 下部のメッセージ（エラーがあればエラー、無ければ選択中の項目のヒント）
func (m model) popupMessage() string {

	if m.errorMsg != "" {
		return errorStyle.Render("! " + m.errorMsg)
	}

	// メニュー・カレンダーを開いている間は、重なって読めないのでヒントは出さない
	if m.selecting || m.picking {
		return ""
	}

	var hint string
	switch m.formField {
	case fieldTitle:
		hint = "Required"
	case fieldStatus, fieldPriority:
		hint = "Space: pick from list   ←/→: cycle"
	case fieldDueDate:
		hint = "Space: calendar   or type YYYY-MM-DD"
	case fieldMemo:
		hint = "Optional note"
	}

	return dimStyle.Render(hint)
}

// ---- ステータス・重要度のメニュー ----

// 選択中の項目の値の位置に、プルダウンのように重ねる。
// 項目名（左側）は隠さず、フォームの枠の内側に収まる。
func (m model) menuLayer(form layer) layer {

	labels := m.selectLabels()
	inner := menuWidth - 4

	title := "Status"
	row := 2 // フォーム内の行（0:空行 1:Title 2:Status 3:Priority …）
	if m.formField == fieldPriority {
		title = "Priority"
		row = 3
	}

	lines := make([]string, len(labels))
	for i, label := range labels {
		text := fmt.Sprintf("%d %s", i+1, label)

		switch {
		case i == m.selectCursor:
			text += strings.Repeat(" ", max(inner-ansi.StringWidth(text), 0))
			lines[i] = lipgloss.NewStyle().
				Background(selectedRowColor).
				Foreground(lipgloss.Color("0")).
				Render(text)

		case m.formField == fieldPriority:
			lines[i] = priorityStyle(task.Priority(label)).Render(text)

		default:
			lines[i] = text
		}
	}

	height := len(labels) + 2
	box := renderBox(lines, menuWidth, height, boxOptions{title: title, color: popupBorderColor})

	return layer{
		content: box,
		x:       min(form.x+2+2+popupLabelW, max(m.width-menuWidth, 0)),
		y:       min(form.y+1+row, max(m.height-height, 0)),
	}
}

// ---- 削除の確認 ----

func (m model) viewDeletePopup() string {

	selected, _ := m.selectedTask()

	width := min(deleteMaxWidth, m.width-4)
	inner := width - 4

	keys := lipgloss.NewStyle().Foreground(deleteColor).Bold(true)

	content := []string{
		"",
		titleStyle.Render("Delete this task?"),
		"",
		ansi.Truncate(`"`+selected.Title+`"`, inner, "…"),
		dimStyle.Render(fmt.Sprintf("%s / Priority %s", selected.Status, selected.Priority)),
		"",
		keys.Render("y") + " Delete    " + keys.Render("n/Esc") + " Cancel",
	}

	popup := m.centered(renderBox(content, width, deleteLines, boxOptions{title: "Delete Task", color: deleteColor}))

	return m.compose(m.popupBackground(), popup)
}

// ---- タイマーの設定 ----

func (m model) viewSettingsPopup() string {

	width := min(popupMaxWidth, m.width-4)
	inner := width - 4
	valueWidth := inner - 2 - settingsLabelW

	s := m.settings

	toggle := func(on, focused bool) string {
		value := "Off"
		if on {
			value = "On"
		}
		if focused {
			return "< " + value + " >"
		}
		return value
	}

	row := func(field settingsField) string {
		focused := s.field == field

		var value string
		switch field {
		case setAuto:
			value = toggle(s.auto, focused)
		case setMove:
			value = toggle(s.move, focused)
		default:
			value = textValue(*s.text(field), s.tail, "(required)", focused, valueWidth)
		}

		return fieldRow(focused, settingsNames[field], settingsLabelW, value)
	}

	content := []string{
		"",
		row(setFocus),
		row(setShort),
		row(setLong),
		row(setCycles),
		row(setAuto),
		row(setMove),
		row(setSoon),
		"",
		m.settingsMessage(),
	}

	popup := m.centered(renderBox(content, width, settingsLines, boxOptions{title: "Settings", color: popupBorderColor}))

	return m.compose(m.popupBackground(), popup)
}

func (m model) settingsMessage() string {

	if m.errorMsg != "" {
		return errorStyle.Render("! " + m.errorMsg)
	}

	var hint string
	switch m.settings.field {
	case setFocus, setShort, setLong:
		hint = "e.g. 25 (minutes), 25m, 90s, 1h30m"
	case setCycles:
		hint = fmt.Sprintf("Focus sessions before a long break (1-%d)", maxCycles)
	case setAuto:
		hint = "Start the next phase automatically (←/→)"
	case setMove:
		hint = fmt.Sprintf("Move a %s task to %s when a focus starts", task.StatusTodo, task.StatusInProgress)
	case setSoon:
		hint = fmt.Sprintf("Highlight tasks due within N days (0-%d)", maxDueSoon)
	}

	return dimStyle.Render(hint)
}

// ---- ステータス変更のメニュー（Space） ----

func (m model) viewStatusMenu() string {

	selected, _ := m.selectedTask()

	width := min(statusMenuWidth, m.width-4)
	inner := width - 4

	lines := []string{
		ansi.Truncate(selected.Title, inner, "…"),
		"",
	}

	for i, status := range statuses {
		text := fmt.Sprintf("%d %s", i+1, status)
		current := status == selected.Status

		switch {
		case i == m.selectCursor:
			if current {
				text += "  (now)"
			}
			text += strings.Repeat(" ", max(inner-ansi.StringWidth(text), 0))
			lines = append(lines, lipgloss.NewStyle().
				Background(selectedRowColor).
				Foreground(lipgloss.Color("0")).
				Render(text))

		case current:
			lines = append(lines, text+dimStyle.Render("  (now)"))

		default:
			lines = append(lines, text)
		}
	}

	popup := m.centered(renderBox(lines, width, statusMenuLines, boxOptions{title: "Move Task", color: popupBorderColor}))

	return m.compose(m.popupBackground(), popup)
}

// ---- 並べ替えのメニュー（o） ----

func (m model) viewSortMenu() string {

	width := min(sortMenuWidth, m.width-4)
	inner := width - 4

	lines := []string{
		dimStyle.Render("Order of tasks in every column"),
		"",
	}

	for i, key := range task.SortKeys {
		text := fmt.Sprintf("%d %-9s %s", i+1, key.Label(), key.Description())
		current := key == m.sortKey

		switch {
		case i == m.selectCursor:
			if current {
				text += "  (now)"
			}
			text += strings.Repeat(" ", max(inner-ansi.StringWidth(text), 0))
			lines = append(lines, lipgloss.NewStyle().
				Background(selectedRowColor).
				Foreground(lipgloss.Color("0")).
				Render(text))

		case current:
			lines = append(lines, text+dimStyle.Render("  (now)"))

		default:
			lines = append(lines, text)
		}
	}

	popup := m.centered(renderBox(lines, width, sortMenuLines, boxOptions{title: "Sort by", color: popupBorderColor}))

	return m.compose(m.popupBackground(), popup)
}
