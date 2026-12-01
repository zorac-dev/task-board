package main

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"learning-go/task"
)

// カレンダーの大きさ
const (
	calendarWidth = 28 // 枠を含む
	calendarLines = 10 // 枠2 + 月名・曜日・6週
	calendarGrid  = 20 // 日付の並びの幅（"Su Mo Tu We Th Fr Sa"）
)

// 時刻を切り捨てて、日付だけ（その日の0時）にする
func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// n か月ずらす。日が存在しなければ、その月の末日にする（1/31 の次の月は 2/28）。
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()

	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()

	return time.Date(first.Year(), first.Month(), min(d, last), 0, 0, 0, 0, t.Location())
}

// 指定した月のカレンダー（日曜始まり・6週分）。月に含まれない日は 0。
func calendarWeeks(year int, month time.Month, loc *time.Location) [6][7]int {
	first := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	offset := int(first.Weekday())
	days := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()

	var weeks [6][7]int
	for d := 1; d <= days; d++ {
		i := offset + d - 1
		weeks[i/7][i%7] = d
	}

	return weeks
}

// ---- 操作 ----

// 期限日の欄の日付（無い・不正なら今日）を選んだ状態で、カレンダーを開く
func (m *model) openDatePicker() {
	today := dateOnly(m.clock())

	date := today
	if d, err := time.ParseInLocation(task.DateLayout, strings.TrimSpace(m.formTask.DueDate), today.Location()); err == nil {
		date = d
	}

	m.picking = true
	m.pickDate = date
}

func (m *model) handlePickMode(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "left", "h":
		m.pickDate = dateOnly(m.pickDate.AddDate(0, 0, -1))
	case "right", "l":
		m.pickDate = dateOnly(m.pickDate.AddDate(0, 0, 1))
	case "up", "k":
		m.pickDate = dateOnly(m.pickDate.AddDate(0, 0, -7))
	case "down", "j":
		m.pickDate = dateOnly(m.pickDate.AddDate(0, 0, 7))

	case "pgup", "[":
		m.pickDate = addMonths(m.pickDate, -1)
	case "pgdown", "]":
		m.pickDate = addMonths(m.pickDate, 1)

	case "t":
		m.pickDate = dateOnly(m.clock())

	case "enter", "space":
		m.formTask.DueDate = m.pickDate.Format(task.DateLayout)
		m.picking = false

	case "c", "backspace", "delete":
		// 期限なしにする
		m.formTask.DueDate = ""
		m.picking = false

	case "esc":
		// カレンダーだけを閉じる（フォームは開いたまま）
		m.picking = false
	}
}

// ---- 描画 ----

var (
	sundayStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	saturdayStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
)

// 画面の中央に重ねるカレンダー
func (m model) calendarLayer() layer {

	cursor := m.pickDate
	today := dateOnly(m.clock())
	inner := calendarWidth - 4
	indent := strings.Repeat(" ", (inner-calendarGrid)/2)

	// 月名（中央揃え）
	title := fmt.Sprintf("%s %d", cursor.Month(), cursor.Year())
	lines := []string{
		strings.Repeat(" ", max((inner-len(title))/2, 0)) + titleStyle.Render(title),
	}

	// 曜日（日曜は赤・土曜は青）
	var header []string
	for i, name := range []string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"} {
		switch i {
		case 0:
			header = append(header, sundayStyle.Render(name))
		case 6:
			header = append(header, saturdayStyle.Render(name))
		default:
			header = append(header, dimStyle.Render(name))
		}
	}
	lines = append(lines, indent+strings.Join(header, " "))

	// 日付
	for _, week := range calendarWeeks(cursor.Year(), cursor.Month(), cursor.Location()) {
		cells := make([]string, 7)

		for col, day := range week {
			if day == 0 {
				cells[col] = "  "
				continue
			}

			style := lipgloss.NewStyle()
			switch col {
			case 0:
				style = sundayStyle
			case 6:
				style = saturdayStyle
			}

			date := time.Date(cursor.Year(), cursor.Month(), day, 0, 0, 0, 0, cursor.Location())
			if date.Equal(today) {
				style = cursorMark.Underline(true) // 今日
			}
			if date.Equal(cursor) {
				style = style.Background(selectedRowColor).Foreground(lipgloss.Color("0")) // カーソル
			}

			cells[col] = style.Render(fmt.Sprintf("%2d", day))
		}

		lines = append(lines, indent+strings.Join(cells, " "))
	}

	box := renderBox(lines, calendarWidth, calendarLines, boxOptions{
		title:  "Due date",
		footer: cursor.Format(task.DateLayout), // いま選んでいる日付
		color:  popupBorderColor,
	})

	return m.centered(box)
}
