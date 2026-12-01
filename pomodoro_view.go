package main

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// タイマーパネルの幅（枠を含む）と高さ
const (
	pomoWidth = 34
	pomoLines = 6 // 枠2 + 内容4
)

// 残り時間を "MM:SS" にする。秒は切り上げるので、
// 開始直後は 25:00 のまま、00:00 になるのは終わった瞬間だけ。
func formatClock(d time.Duration) string {
	seconds := int((max(d, 0) + time.Second - 1) / time.Second)
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

// 時間の表記（5m, 25m, 90s など）
func formatDuration(d time.Duration) string {
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", d/time.Minute)
	}
	return d.String()
}

// フェーズごとの色
func (p pomodoro) color() color.Color {
	switch p.phase {
	case phaseShortBreak:
		return lipgloss.Color("2") // 緑
	case phaseLongBreak:
		return lipgloss.Color("4") // 青
	}
	return lipgloss.Color("1") // 赤
}

// 紐づけているタスクの名前
func (m model) pomoTaskTitle() string {
	if m.pomo.taskID == 0 {
		return ""
	}
	for _, t := range m.tasks {
		if t.ID == m.pomo.taskID {
			return t.Title
		}
	}
	return "(deleted task)"
}

// 1行のサマリー（フォーム画面・ウィンドウタイトル用）
func (m model) pomoSummary() string {
	return fmt.Sprintf("%s %s", formatClock(m.pomo.timeLeft()), m.pomo.phase)
}

// 右側のタイマーパネル
func (m model) viewPomodoro(width int) string {

	p := m.pomo
	inner := width - 4 // 枠(2) + 余白(2)

	accent := lipgloss.NewStyle().Foreground(p.color()).Bold(true)

	// 1行目：フェーズと状態
	line1 := accent.Render(p.phase.String()) + "  " + dimStyle.Render(p.state.String())

	// 2行目：残り時間と進捗バー
	total := p.cfg.duration(p.phase)
	progress := 0.0
	if total > 0 {
		progress = 1 - float64(p.timeLeft())/float64(total)
	}
	progress = min(max(progress, 0), 1)

	clock := formatClock(p.timeLeft())
	const suffixWidth = 5 // " 100%"
	bar := max(inner-ansi.StringWidth(clock)-1-suffixWidth, 1)
	filled := int(progress * float64(bar))

	line2 := accent.Render(clock) + " " +
		accent.Render(strings.Repeat("█", filled)) +
		dimStyle.Render(strings.Repeat("░", bar-filled)) +
		fmt.Sprintf(" %3d%%", int(progress*100))

	// 3行目：サイクルと次のフェーズ
	var dots strings.Builder
	for i := 0; i < p.cfg.cycles; i++ {
		if i < p.cycleDone {
			dots.WriteString("[#]")
		} else {
			dots.WriteString("[ ]")
		}
	}
	line3 := dots.String() + dimStyle.Render("  Next: "+m.pomoNext())

	// 4行目：紐づけているタスク（開始前はヒント）
	var line4 string
	switch {
	case m.pomo.taskID != 0:
		line4 = "Task: " + m.pomoTaskTitle()
	case p.active():
		line4 = dimStyle.Render("Task: (none)")
	default:
		line4 = dimStyle.Render("p: start on selected task")
	}

	lines := []string{line1, line2, line3, line4}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], inner, "…")
	}

	return renderBox(lines, width, pomoLines, boxOptions{title: "Pomodoro", color: p.color()})
}

// 現在のフェーズの次に来るもの
func (m model) pomoNext() string {
	p := m.pomo
	if p.phase == phaseFocus {
		if p.cycleDone+1 >= p.cfg.cycles {
			return "Long " + formatDuration(p.cfg.longBreak)
		}
		return "Short " + formatDuration(p.cfg.shortBreak)
	}
	return "Focus " + formatDuration(p.cfg.focus)
}
