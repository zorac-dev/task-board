package main

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
	"learning-go/task"
)

// 期限までの日数の表示（詳細パネル用）。「あと2日」「今日まで」「3日超過」。
func dueLabel(days int) string {
	switch {
	case days < 0:
		return fmt.Sprintf("%d日超過", -days)
	case days == 0:
		return "今日まで"
	}
	return fmt.Sprintf("あと%d日", days)
}

// 短い表示（列の中で、幅に余裕があるときだけ使う）。「2日」「今日」「-3日」。
func dueBadge(days int) string {
	n := min(abs(days), 99)

	switch {
	case days < 0:
		return fmt.Sprintf("-%d日", n)
	case days == 0:
		return "今日"
	}
	return fmt.Sprintf("%d日", n)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// 期限の緊急度ごとの色（期限切れ=赤、今日・近い=黄）
func urgencyColor(u task.Urgency) color.Color {
	switch u {
	case task.UrgencyOverdue:
		return lipgloss.Color("1")
	case task.UrgencyToday, task.UrgencySoon:
		return lipgloss.Color("3")
	}
	return nil
}

// 緊急度の文字の装飾（今日・期限切れは太字）
func urgencyStyle(u task.Urgency) lipgloss.Style {
	style := lipgloss.NewStyle()

	if c := urgencyColor(u); c != nil {
		style = style.Foreground(c)
	}
	if u == task.UrgencyToday || u == task.UrgencyOverdue {
		style = style.Bold(true)
	}

	return style
}

// 列の中の行の目印。期限切れ・今日は「! 」、近いものは「* 」。
func urgencyMark(u task.Urgency) string {
	switch u {
	case task.UrgencyOverdue, task.UrgencyToday:
		return "! "
	case task.UrgencySoon:
		return "* "
	}
	return "  "
}
