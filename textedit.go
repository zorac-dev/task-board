package main

import (
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// 1行入力の編集（追加・編集フォームと設定画面で共通）。
//
// カーソル位置は「カーソルより右にある文字数（tail）」で持つ。
// 0 なら末尾なので、ゼロ値のまま・値を直接セットしたときも「末尾に入力」になる。

// tail を 0〜文字数の範囲に収める
func clampTail(s string, tail int) int {
	return min(max(tail, 0), utf8.RuneCountInString(s))
}

// カーソル位置（先頭から数えた文字数）に text を挿入する。カーソルは挿入した文字の後ろに残る。
func insertAtTail(s string, tail int, text string) string {
	r := []rune(s)
	at := len(r) - clampTail(s, tail)

	return string(r[:at]) + text + string(r[at:])
}

// カーソルの左の1文字を削除する
func deleteBeforeTail(s string, tail int) string {
	r := []rune(s)
	at := len(r) - clampTail(s, tail)
	if at == 0 {
		return s
	}

	return string(r[:at-1]) + string(r[at:])
}

// カーソルの右（カーソル位置）の1文字を削除する。新しい tail も返す。
func deleteAtTail(s string, tail int) (string, int) {
	tail = clampTail(s, tail)
	if tail == 0 {
		return s, 0
	}

	r := []rune(s)
	at := len(r) - tail

	return string(r[:at]) + string(r[at+1:]), tail - 1
}

// 編集キー（カーソル移動・削除）を処理する。処理したら true。
// 文字の入力（msg.Text）は含まない。
func applyEditKey(key string, value *string, tail *int) bool {
	n := utf8.RuneCountInString(*value)
	*tail = clampTail(*value, *tail)

	switch key {
	case "left", "ctrl+b":
		*tail = min(*tail+1, n)

	case "right", "ctrl+f":
		*tail = max(*tail-1, 0)

	case "home", "ctrl+a":
		*tail = n

	case "end", "ctrl+e":
		*tail = 0

	case "backspace":
		*value = deleteBeforeTail(*value, *tail)

	case "delete", "ctrl+d":
		*value, *tail = deleteAtTail(*value, *tail)

	case "ctrl+u":
		// 項目を全削除
		*value = ""
		*tail = 0

	default:
		return false
	}

	return true
}

// 入力中の文字列を、幅 width の中に収まるように切り出す。
// カーソルが必ず見える位置にし、画面上のカーソルの列（0 始まり）も返す。
// 全角文字は2桁として数える。
func textView(value string, tail, width int) (string, int) {
	width = max(width, 2)

	r := []rune(value)
	cur := len(r) - clampTail(value, tail)

	before := ansi.StringWidth(string(r[:cur]))
	after := ansi.StringWidth(string(r[cur:]))

	// 全部入るなら、そのまま表示する（末尾にいるときもカーソル用に1桁使う）
	if before+max(after, 1) <= width {
		return value, before
	}

	// 入りきらないとき：カーソルの右側は幅の1/3（最低3桁）まで見せ、残りを左側に使う。
	// 3桁あれば、カーソルの下が全角文字でも、後ろに続く「…」と一緒に収まる。
	// 左が切れるときは先頭に「…」を付ける。
	right := min(max(after, 1), max(width/3, 3), width-1)
	leftBudget := width - right

	start := 0
	for start < cur {
		w := ansi.StringWidth(string(r[start:cur]))
		if start > 0 {
			w++ // 「…」の分
		}
		if w <= leftBudget {
			break
		}
		start++
	}

	prefix := ""
	col := ansi.StringWidth(string(r[start:cur]))
	if start > 0 {
		prefix = "…"
		col++
	}

	visible := ansi.Truncate(prefix+string(r[start:]), width, "…")

	return visible, min(col, width-1)
}
