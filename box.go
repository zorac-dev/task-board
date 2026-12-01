package main

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// 枠の設定
type boxOptions struct {
	title  string      // 上の枠線に埋め込むタイトル
	footer string      // 下の枠線の右側に埋め込む文字（"3 of 11" など）
	color  color.Color // 枠線の色（nil なら端末の既定色）
}

// タイトルを枠線に埋め込んだ箱を描く（lazygit 風）。
//
//	╭─ Title ────────────╮
//	│ content            │
//	╰──────────── 3 of 9 ─╯
//
// width / height は枠を含む。content は左右に余白1つを付け、幅に合わせて
// 切り詰め・右側を空白で埋める。行数が足りなければ空行で埋める。
func renderBox(lines []string, width, height int, o boxOptions) string {

	width = max(width, 4)
	height = max(height, 2)

	border := lipgloss.RoundedBorder()

	edge := lipgloss.NewStyle()
	titleStyle := lipgloss.NewStyle().Bold(true)
	if o.color != nil {
		edge = edge.Foreground(o.color)
		titleStyle = titleStyle.Foreground(o.color)
	}

	// 上の枠：角 + ─ + " タイトル " + ─… + 角（タイトル以外で5桁使う）
	var top string
	if title := ansi.Truncate(o.title, width-5, "…"); title != "" {
		fill := width - 5 - ansi.StringWidth(title)
		top = edge.Render(border.TopLeft+border.Top) +
			titleStyle.Render(" "+title+" ") +
			edge.Render(strings.Repeat(border.Top, max(fill, 0))+border.TopRight)
	} else {
		top = edge.Render(border.TopLeft + strings.Repeat(border.Top, width-2) + border.TopRight)
	}

	// 下の枠：角 + ─… + " 右下の文字 " + ─ + 角
	var bottom string
	if footer := ansi.Truncate(o.footer, width-5, "…"); footer != "" {
		fill := width - 5 - ansi.StringWidth(footer)
		bottom = edge.Render(border.BottomLeft+strings.Repeat(border.Bottom, max(fill, 0))) +
			lipgloss.NewStyle().Faint(true).Render(" "+footer+" ") +
			edge.Render(border.Bottom+border.BottomRight)
	} else {
		bottom = edge.Render(border.BottomLeft + strings.Repeat(border.Bottom, width-2) + border.BottomRight)
	}

	inner := width - 4 // 左右の枠(2) + 余白(2)
	left, right := edge.Render(border.Left), edge.Render(border.Right)

	rows := []string{top}
	for i := 0; i < height-2; i++ {
		content := ""
		if i < len(lines) {
			content = ansi.Truncate(lines[i], inner, "…")
		}
		pad := strings.Repeat(" ", max(inner-ansi.StringWidth(content), 0))
		rows = append(rows, left+" "+content+pad+" "+right)
	}
	rows = append(rows, bottom)

	return strings.Join(rows, "\n")
}

// 背景を薄くする色（ポップアップを開いている間の背景に使う）
var dimBackgroundStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

// 画面全体を、色や強調を取り除いた灰色の表示にする
func dim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = dimBackgroundStyle.Render(l)
	}
	return strings.Join(lines, "\n")
}
