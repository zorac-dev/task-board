package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestInsertAndDeleteAtTail(t *testing.T) {
	// 「あいう」の「あ」と「い」の間（右に2文字）に挿入
	if got := insertAtTail("あいう", 2, "X"); got != "あXいう" {
		t.Errorf("途中への挿入: %q", got)
	}
	if got := insertAtTail("あいう", 0, "え"); got != "あいうえ" {
		t.Errorf("末尾への挿入: %q", got)
	}
	if got := insertAtTail("あいう", 3, "X"); got != "Xあいう" {
		t.Errorf("先頭への挿入: %q", got)
	}
	// 範囲外の tail は補正される
	if got := insertAtTail("あ", 99, "X"); got != "Xあ" {
		t.Errorf("範囲外: %q", got)
	}
	if got := insertAtTail("あ", -5, "X"); got != "あX" {
		t.Errorf("負の値: %q", got)
	}

	if got := deleteBeforeTail("あいう", 1); got != "あう" {
		t.Errorf("カーソルの左を削除: %q", got)
	}
	if got := deleteBeforeTail("あいう", 3); got != "あいう" {
		t.Errorf("先頭では何も消えないはず: %q", got)
	}
	if got := deleteBeforeTail("", 0); got != "" {
		t.Errorf("空文字: %q", got)
	}

	got, tail := deleteAtTail("あいう", 2)
	if got != "あう" || tail != 1 {
		t.Errorf("カーソル位置の文字を削除: %q tail=%d", got, tail)
	}
	got, tail = deleteAtTail("あいう", 0)
	if got != "あいう" || tail != 0 {
		t.Errorf("末尾では何も消えないはず: %q tail=%d", got, tail)
	}
}

func TestApplyEditKey(t *testing.T) {
	value, tail := "あいう", 0

	run := func(keys ...string) {
		t.Helper()
		for _, k := range keys {
			if !applyEditKey(k, &value, &tail) {
				t.Fatalf("%q が処理されませんでした", k)
			}
		}
	}

	run("left", "left")
	if tail != 2 {
		t.Fatalf("←2回: tail=%d", tail)
	}
	run("left", "left", "left") // 先頭で止まる
	if tail != 3 {
		t.Fatalf("先頭で止まるはず: tail=%d", tail)
	}
	run("right")
	if tail != 2 {
		t.Fatalf("→: tail=%d", tail)
	}
	run("end")
	if tail != 0 {
		t.Fatalf("End: tail=%d", tail)
	}
	run("right") // 末尾で止まる
	if tail != 0 {
		t.Fatalf("末尾で止まるはず: tail=%d", tail)
	}
	run("home")
	if tail != 3 {
		t.Fatalf("Home: tail=%d", tail)
	}

	run("delete") // 先頭の「あ」
	if value != "いう" || tail != 2 {
		t.Fatalf("Delete: %q tail=%d", value, tail)
	}
	run("end", "backspace")
	if value != "い" || tail != 0 {
		t.Fatalf("Backspace: %q tail=%d", value, tail)
	}
	run("ctrl+u")
	if value != "" || tail != 0 {
		t.Fatalf("Ctrl+U: %q tail=%d", value, tail)
	}
	run("backspace", "delete", "left", "right", "home", "end") // 空でもパニックしない

	if applyEditKey("a", &value, &tail) || applyEditKey("enter", &value, &tail) {
		t.Error("文字キー・Enter は編集キーではない")
	}
}

// どの位置・幅でも、カーソルが見える範囲に収まり、カーソルの下に正しい文字が来る
func TestTextViewKeepsCursorVisible(t *testing.T) {
	values := []string{
		"",
		"abc",
		"短い",
		"買い物に行く",
		strings.Repeat("あ", 30),
		strings.Repeat("abc日本語def", 8),
	}

	for _, value := range values {
		runes := []rune(value)
		for width := 6; width <= 30; width += 3 {
			for tail := 0; tail <= len(runes); tail++ {
				visible, col := textView(value, tail, width)

				if w := ansi.StringWidth(visible); w > width {
					t.Fatalf("%q tail=%d width=%d: 幅を超えています: %d (%q)", value, tail, width, w, visible)
				}
				if col < 0 || col >= width {
					t.Fatalf("%q tail=%d width=%d: カーソルが範囲外: %d", value, tail, width, col)
				}

				// カーソルの左側の幅 = col、カーソルの下の文字 = 元の文字列のその位置の文字
				before := ansi.Truncate(visible, col, "")
				if ansi.StringWidth(before) != col {
					t.Fatalf("%q tail=%d width=%d: カーソルが文字の途中: %q col=%d", value, tail, width, visible, col)
				}

				cur := len(runes) - tail
				if cur < len(runes) {
					rest := strings.TrimPrefix(visible, before)
					if r, _ := utf8.DecodeRuneInString(rest); r != runes[cur] {
						t.Fatalf("%q tail=%d width=%d: カーソルの下の文字が違う: %q (col=%d, want %q)", value, tail, width, visible, col, string(runes[cur]))
					}
				}
			}
		}
	}
}

func TestTextViewShortValueIsUnchanged(t *testing.T) {
	visible, col := textView("あいう", 0, 20)
	if visible != "あいう" || col != 6 {
		t.Errorf("短い文字列はそのまま: %q col=%d", visible, col)
	}

	visible, col = textView("あいう", 2, 20)
	if visible != "あいう" || col != 2 {
		t.Errorf("途中にカーソル: %q col=%d", visible, col)
	}
}
