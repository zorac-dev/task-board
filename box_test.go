package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func plain(s string) []string { return strings.Split(ansi.Strip(s), "\n") }

func TestRenderBoxTitleAndFooter(t *testing.T) {
	out := renderBox([]string{"a", "b"}, 30, 5, boxOptions{title: "Title", footer: "3 of 9"})
	lines := plain(out)

	if len(lines) != 5 {
		t.Fatalf("行数: %d", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 30 {
			t.Errorf("%d行目の幅: %d (%q)", i, w, l)
		}
	}

	if !strings.HasPrefix(lines[0], "╭─ Title ─") || !strings.HasSuffix(lines[0], "─╮") {
		t.Errorf("タイトルが枠線に埋め込まれていません: %q", lines[0])
	}
	if !strings.HasSuffix(lines[4], " 3 of 9 ─╯") || !strings.HasPrefix(lines[4], "╰─") {
		t.Errorf("右下の表示: %q", lines[4])
	}
	if lines[1] != "│ a                          │" {
		t.Errorf("内容の行: %q", lines[1])
	}
}

func TestRenderBoxWithoutTitle(t *testing.T) {
	lines := plain(renderBox(nil, 10, 3, boxOptions{}))
	want := []string{"╭────────╮", "│        │", "╰────────╯"}

	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("%d行目: got=%q, want=%q", i, lines[i], want[i])
		}
	}
}

func TestRenderBoxCJKAndTruncation(t *testing.T) {
	// 長い全角タイトル・内容でも、幅がぴったり揃う
	for w := 8; w <= 40; w++ {
		out := renderBox(
			[]string{"とても長い日本語の内容がここに入ります", "short"},
			w, 4,
			boxOptions{title: "とても長い日本語のタイトル", footer: "100 of 200"},
		)
		for i, l := range plain(out) {
			if sw := ansi.StringWidth(l); sw != w {
				t.Fatalf("幅%d: %d行目の幅=%d (%q)", w, i, sw, l)
			}
		}
	}

	out := strings.Join(plain(renderBox([]string{"とても長い日本語の内容がここに入ります"}, 20, 3, boxOptions{title: "とても長い日本語のタイトル"})), "\n")
	if strings.Count(out, "…") != 2 {
		t.Errorf("タイトルと内容がそれぞれ切り詰められるはず:\n%s", out)
	}
}

func TestRenderBoxPadsMissingLinesAndIgnoresExtra(t *testing.T) {
	lines := plain(renderBox([]string{"1"}, 12, 5, boxOptions{}))
	if len(lines) != 5 || lines[2] != "│          │" {
		t.Errorf("足りない行は空行で埋めるはず: %q", lines)
	}

	lines = plain(renderBox([]string{"1", "2", "3", "4", "5"}, 12, 4, boxOptions{}))
	if len(lines) != 4 || strings.Contains(strings.Join(lines, ""), "3") {
		t.Errorf("はみ出す行は切り捨てるはず: %q", lines)
	}
}

func TestRenderBoxTinySizesDoNotPanic(t *testing.T) {
	for w := -2; w <= 6; w++ {
		for h := -2; h <= 3; h++ {
			out := renderBox([]string{"abc"}, w, h, boxOptions{title: "title", footer: "footer"})
			for _, l := range plain(out) {
				if ansi.StringWidth(l) != max(w, 4) {
					t.Fatalf("%dx%d: 幅が揃っていません: %q", w, h, l)
				}
			}
		}
	}
}

func TestDim(t *testing.T) {
	in := "\x1b[31mred\x1b[0m \x1b[1mbold\x1b[0m\nline2\n"
	out := dim(in)

	if got := ansi.Strip(out); got != "red bold\nline2\n" {
		t.Errorf("文字が変わっています: %q", got)
	}
	if strings.Contains(out, "\x1b[31m") || strings.Contains(out, "\x1b[1m") {
		t.Errorf("元の色・強調が残っています: %q", out)
	}
	if !strings.Contains(out, "38;5;240") {
		t.Errorf("灰色になっていません: %q", out)
	}
	if strings.Count(out, "\n") != 2 {
		t.Errorf("行数が変わっています")
	}
}
