package main

import (
	"learning-go/task"
	"time"
)

// モード
type mode int

const (
	modeNormal mode = iota
	modeAdd
	modeEdit
	modeConfirmDelete
	modeSettings   // タイマーの設定画面
	modeStatusMenu // Space で開く、ステータス変更のメニュー
	modeSortMenu   // o で開く、並べ替えのメニュー
)

// フォームの入力項目
type formField int

const (
	fieldTitle formField = iota
	fieldStatus
	fieldPriority
	fieldDueDate
	fieldMemo
)

// 順序を規定
var statuses = []task.Status{
	task.StatusTodo,
	task.StatusInProgress,
	task.StatusProcessed,
	task.StatusCompleted,
}

var priorities = []task.Priority{
	task.PriorityHigh,
	task.PriorityMedium,
	task.PriorityLow,
}

type model struct {
	tasks []task.Task
	path  string // 保存先ファイル

	//カンバン操作
	column int // 選択中の列
	cursor int // 列内の選択位置
	scroll int // 選択中の列の表示開始位置

	//app状態
	mode     mode
	nextID   int
	errorMsg string
	notice   string // 「集中が終わりました」などのお知らせ

	// ポモドーロタイマー
	pomo         pomodoro
	settings     settingsForm // 設定画面の入力状態
	settingsPath string       // 設定の保存先（空なら保存しない）
	stored       pomoConfig   // 設定ファイルに保存されている内容（起動オプションの上書きを含まない）

	// 表示
	sortKey task.SortKey // 各列の並べ替えの基準
	dueSoon int          // 期限が何日以内なら「近い」として強調するか

	//画面サイズ
	width  int
	height int

	// 追加・編集フォーム
	formField formField
	formTask  task.Task
	formTail  int // 入力中の項目のカーソル位置（カーソルより右の文字数。0 なら末尾）

	// フォームの中のメニュー（ステータス・重要度の選択）。
	// ステータス変更のメニュー（modeStatusMenu）も、同じカーソルを使う。
	selecting    bool
	selectCursor int

	// フォームの中の日付ピッカー（期限日）
	picking  bool
	pickDate time.Time
}
