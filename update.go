package main

import (
	"fmt"
	"learning-go/task"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {

	switch msg := msg.(type) {

	//画面サイズ変更
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.adjustScroll()

	// ポモドーロの時間経過（どのモードでも進める）
	case pomoTickMsg:
		return m.handlePomoTick(msg)

	// 貼り付け（フォーム入力中のみ受け付ける）
	case tea.PasteMsg:
		switch m.mode {
		case modeAdd, modeEdit:
			if !m.selecting && !m.picking {
				m.appendText(msg.Content)
			}
		case modeSettings:
			m.appendSettingsText(msg.Content)
		}

	case tea.KeyPressMsg:
		m.errorMsg = "" // エラーは次のキー入力で消す
		m.notice = ""

		// どのモードでも Ctrl+C で終了できるようにする
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

		var cmd tea.Cmd
		changed := false // 変更有無

		//モードごとの処理
		switch m.mode {
		case modeNormal:
			cmd, changed = m.handleNormalMode(msg)

		case modeAdd, modeEdit:
			changed = m.handleFormMode(msg)

		case modeConfirmDelete:
			changed = m.handleConfirmDeleteMode(msg)

		case modeSettings:
			m.handleSettingsMode(msg)

		case modeStatusMenu:
			changed = m.handleStatusMenuMode(msg)

		case modeSortMenu:
			m.handleSortMenuMode(msg)
		}

		// 選択位置・スクロール位置を範囲内に収める
		m.adjustScroll()

		//変更ありの場合はファイル保存
		if changed {
			if err := saveTasks(m.path, m.tasks); err != nil {
				m.errorMsg = "Failed to save tasks: " + err.Error()
			}
		}

		return m, cmd
	}

	return m, nil
}

// ノーマルモード
func (m *model) handleNormalMode(msg tea.KeyPressMsg) (tea.Cmd, bool) {

	switch msg.String() {
	case "left", "h":
		m.moveColumn(-1)

	case "right", "l":
		m.moveColumn(1)

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}

	case "down", "j":
		// 範囲外は adjustScroll が補正する
		m.cursor++

	case "space":
		// ステータスを選んで変更するメニュー
		if selected, ok := m.selectedTask(); ok {
			m.mode = modeStatusMenu
			m.selectCursor = max(slices.Index(statuses, selected.Status), 0)
		}

	case "L", "shift+right":
		// 次のステータスへ移動（最後で止まる）
		return nil, m.moveTask(1, false)

	case "H", "shift+left":
		// 前のステータスへ移動（先頭で止まる）
		return nil, m.moveTask(-1, false)

	case "a", "n":
		m.mode = modeAdd
		m.formField = fieldTitle
		m.formTail = 0
		m.formTask = task.Task{
			Status:   statuses[m.column], // 今開いている列のステータスを初期値にする
			Priority: task.PriorityMedium,
		}

	case "e", "enter":
		selected, ok := m.selectedTask()
		if !ok {
			return nil, false
		}

		m.mode = modeEdit
		m.formField = fieldTitle
		m.formTail = 0
		m.formTask = selected

	case "d":
		if _, ok := m.selectedTask(); ok {
			m.mode = modeConfirmDelete
		}

	case "p":
		// 選択中のタスクで集中を開始 / 一時停止
		selected, hasTask := m.selectedTask()

		id := 0
		if hasTask {
			id = selected.ID
		}

		startingFocus := m.pomo.state == pomoIdle && m.pomo.phase == phaseFocus
		cmd := m.pomo.toggle(id)

		// 集中を始めたら、未着手のタスクは「処理中」へ移す
		// （一時停止からの再開・休憩・他のステータスのタスクでは動かさない）
		if hasTask && startingFocus && m.pomo.cfg.moveOnStart && selected.Status == task.StatusTodo {
			m.setTaskStatus(id, task.StatusInProgress)
			m.notice = fmt.Sprintf("Moved %q to %s.", selected.Title, task.StatusInProgress)
			return cmd, true
		}

		return cmd, false

	case "x":
		// タイマーをリセット
		m.pomo.reset()

	case "t":
		// タイマーの設定画面
		m.openSettings()

	case "o":
		// 並べ替えのメニュー
		m.mode = modeSortMenu
		m.selectCursor = max(slices.Index(task.SortKeys, m.sortKey), 0)

	case "s":
		// 次のフェーズへスキップ（完走の記録は付かない）
		return m.pomo.skip(), false

	case "q":
		return tea.Quit, false
	}

	return nil, false
}

// ポモドーロの tick を処理する
func (m model) handlePomoTick(msg pomoTickMsg) (tea.Model, tea.Cmd) {

	cmd, event := m.pomo.handleTick(msg)

	switch event {
	case pomoFocusDone:
		m.creditPomodoro()
	case pomoBreakDone:
		m.notice = "Break is over. Ready to focus?"
	}

	return m, cmd
}

// 集中をやり切ったタスクの完走回数を増やして保存する
func (m *model) creditPomodoro() {

	index := slices.IndexFunc(m.tasks, func(t task.Task) bool {
		return t.ID == m.pomo.taskID
	})

	// 紐づけたタスクが無い（未選択・途中で削除）ときは記録せず、お知らせだけ出す
	if index < 0 {
		m.notice = "Focus complete! Time for a break."
		return
	}

	m.tasks[index].Pomodoros++
	m.notice = fmt.Sprintf("Focus complete! %q: %d pomodoro(s). Time for a break.",
		m.tasks[index].Title, m.tasks[index].Pomodoros)

	if err := saveTasks(m.path, m.tasks); err != nil {
		m.errorMsg = "Failed to save tasks: " + err.Error()
	}
}

// 削除確認モード
func (m *model) handleConfirmDeleteMode(msg tea.KeyPressMsg) bool {
	m.mode = modeNormal

	// y 以外のキーはすべてキャンセル
	if msg.String() != "y" && msg.String() != "Y" {
		return false
	}

	index, ok := m.selectedTaskIndex()
	if !ok {
		return false
	}

	m.tasks = slices.Delete(m.tasks, index, index+1)
	return true
}

// 追加・編集フォームの共通処理
func (m *model) handleFormMode(msg tea.KeyPressMsg) bool {

	// メニュー・カレンダーを開いている間は、それだけがキーを受け取る
	if m.selecting {
		m.handleSelectMode(msg)
		return false
	}
	if m.picking {
		m.handlePickMode(msg)
		return false
	}

	// 文字入力の項目では、カーソル移動（←/→/Home/End）と削除（Backspace/Delete/Ctrl+U）を先に処理する
	if m.isTextField() {
		value := m.getFormFieldValue()
		if applyEditKey(msg.String(), &value, &m.formTail) {
			m.setFormFieldValue(value)
			return false
		}
	}

	switch msg.String() {
	case "enter":
		return m.submitForm()

	case "esc":
		m.closeForm()

	case "tab", "down":
		m.moveFormField(1)

	case "shift+tab", "up":
		m.moveFormField(-1)

	// 文字入力の項目では上で処理済み。ここへ来るのはステータス・重要度の項目だけ
	case "left":
		m.changeFormChoice(-1)

	case "right":
		m.changeFormChoice(1)

	case "space":
		// 期限日ではカレンダー、ステータス・重要度では一覧メニューを開く。
		// タイトル・メモでは空白を入力する
		switch m.formField {
		case fieldDueDate:
			m.openDatePicker()
		case fieldStatus, fieldPriority:
			m.openSelect()
		default:
			m.appendText(" ")
		}

	default:
		m.appendText(msg.Text)
	}

	return false
}

// フォームの内容を確定（追加モードなら新規作成、編集モードなら更新）
func (m *model) submitForm() bool {

	title := strings.TrimSpace(m.formTask.Title)
	if title == "" {
		m.errorMsg = "Title is required"
		m.formField = fieldTitle
		m.formTail = 0
		return false
	}

	due, err := task.ValidateDueDate(m.formTask.DueDate)
	if err != nil {
		m.errorMsg = err.Error()
		m.formField = fieldDueDate
		m.formTail = 0
		return false
	}

	m.formTask.Title = title
	m.formTask.DueDate = due
	m.formTask.Memo = strings.TrimSpace(m.formTask.Memo)

	if m.mode == modeAdd {
		m.formTask.ID = m.nextID
		m.nextID++
		m.tasks = append(m.tasks, m.formTask)
	} else {
		// 編集前のタスクをIDで探す
		index := slices.IndexFunc(m.tasks, func(t task.Task) bool {
			return t.ID == m.formTask.ID
		})
		if index < 0 {
			m.errorMsg = "The task no longer exists"
			m.closeForm()
			return false
		}
		m.tasks[index] = m.formTask
	}

	// 追加・更新したタスクを選択状態にする（ステータスを変えた場合は列も移動）
	id := m.formTask.ID
	m.closeForm()
	m.selectTask(id)

	return true
}

// フォームを閉じる
func (m *model) closeForm() {
	m.mode = modeNormal
	m.formTask = task.Task{}
	m.formTail = 0
}

// 入力項目の移動
func (m *model) moveFormField(direction int) {
	const fieldCount = int(fieldMemo) + 1
	m.formField = formField((int(m.formField) + direction + fieldCount) % fieldCount)
	m.formTail = 0 // 項目を移ったら、カーソルは末尾
}

// 文字入力ができる項目か
func (m model) isTextField() bool {
	switch m.formField {
	case fieldTitle, fieldDueDate, fieldMemo:
		return true
	}
	return false
}

// ステータス・重要度の候補を切り替える
func (m *model) changeFormChoice(direction int) {
	switch m.formField {
	case fieldStatus:
		m.changeStatus(direction)
	case fieldPriority:
		m.changePriority(direction)
	}
}

func (m *model) changeStatus(direction int) {
	i := slices.Index(statuses, m.formTask.Status)
	if i < 0 {
		i = 0
	}
	m.formTask.Status = statuses[(i+direction+len(statuses))%len(statuses)]
}

func (m *model) changePriority(direction int) {
	i := slices.Index(priorities, m.formTask.Priority)
	if i < 0 {
		i = 0
	}
	m.formTask.Priority = priorities[(i+direction+len(priorities))%len(priorities)]
}

func (m model) getFormFieldValue() string {
	switch m.formField {
	case fieldTitle:
		return m.formTask.Title
	case fieldDueDate:
		return m.formTask.DueDate
	case fieldMemo:
		return m.formTask.Memo
	default:
		return ""
	}
}

func (m *model) setFormFieldValue(value string) {
	switch m.formField {
	case fieldTitle:
		m.formTask.Title = value
	case fieldDueDate:
		m.formTask.DueDate = value
	case fieldMemo:
		m.formTask.Memo = value
	}
}

// 入力中の項目のカーソル位置に文字を挿入
func (m *model) appendText(text string) {
	if !m.isTextField() || text == "" {
		return
	}

	// 改行・タブは1行入力に収まるよう空白に置き換える
	text = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(text)

	m.setFormFieldValue(insertAtTail(m.getFormFieldValue(), m.formTail, text))
}

// 列の移動（選択位置はなるべく維持する）
func (m *model) moveColumn(direction int) {
	next := m.column + direction
	if next < 0 || next >= len(statuses) {
		return
	}

	m.column = next
	m.scroll = 0
}

// 選択しているタスクを隣のステータスへ移動し、選択も追従させる
func (m *model) moveTask(direction int, wrap bool) bool {
	index, ok := m.selectedTaskIndex()
	if !ok {
		return false
	}

	current := slices.Index(statuses, m.tasks[index].Status)
	next := current + direction

	if wrap {
		next = (next + len(statuses)) % len(statuses)
	} else if next < 0 || next >= len(statuses) {
		return false
	}

	m.tasks[index].Status = statuses[next]
	m.selectTask(m.tasks[index].ID)

	return true
}

// 指定IDのタスクを選択状態にする
func (m *model) selectTask(id int) {
	grouped := m.grouped()

	for column, status := range statuses {
		for i, t := range grouped[status] {
			if t.ID == id {
				m.column = column
				m.cursor = i
				m.scroll = 0
				return
			}
		}
	}
}

// 選択中の列のタスク一覧
func (m model) columnTasks() []task.Task {
	return m.grouped()[statuses[m.column]]
}

// 選択しているTaskを取得
func (m model) selectedTask() (task.Task, bool) {
	tasks := m.columnTasks()

	if m.cursor < 0 || m.cursor >= len(tasks) {
		return task.Task{}, false
	}

	return tasks[m.cursor], true
}

// 選択しているTaskのIndexを取得
func (m model) selectedTaskIndex() (int, bool) {
	selected, ok := m.selectedTask()
	if !ok {
		return 0, false
	}

	for i, t := range m.tasks {
		if t.ID == selected.ID {
			return i, true
		}
	}

	return 0, false
}

// カーソルを範囲内に収め、カーソルが画面内に見えるようスクロール位置を調整
func (m *model) adjustScroll() {
	total := len(m.columnTasks())

	if total == 0 {
		m.cursor = 0
		m.scroll = 0
		return
	}

	m.cursor = min(max(m.cursor, 0), total-1)

	rows := m.visibleRows()

	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+rows {
		m.scroll = m.cursor - rows + 1
	}

	m.scroll = min(max(m.scroll, 0), max(total-rows, 0))
}

// ---- ステータス・重要度のメニュー ----

// メニューの選択肢
func (m model) selectLabels() []string {
	var labels []string

	switch m.formField {
	case fieldStatus:
		for _, s := range statuses {
			labels = append(labels, string(s))
		}
	case fieldPriority:
		for _, p := range priorities {
			labels = append(labels, string(p))
		}
	}

	return labels
}

// 現在の値を選んだ状態でメニューを開く
func (m *model) openSelect() {
	labels := m.selectLabels()
	if len(labels) == 0 {
		return
	}

	current := string(m.formTask.Status)
	if m.formField == fieldPriority {
		current = string(m.formTask.Priority)
	}

	m.selecting = true
	m.selectCursor = max(slices.Index(labels, current), 0)
}

func (m *model) handleSelectMode(msg tea.KeyPressMsg) {
	count := len(m.selectLabels())
	key := msg.String()

	switch key {
	case "up", "k":
		m.selectCursor = max(m.selectCursor-1, 0)

	case "down", "j":
		m.selectCursor = min(m.selectCursor+1, count-1)

	case "enter", "space":
		m.chooseOption(m.selectCursor)

	case "esc":
		// メニューだけを閉じる（フォームは開いたまま）
		m.selecting = false

	default:
		// 数字キーで直接選ぶ
		if len(key) == 1 && key[0] >= '1' && int(key[0]-'0') <= count {
			m.chooseOption(int(key[0] - '1'))
		}
	}
}

// 選択肢を確定してメニューを閉じる
func (m *model) chooseOption(index int) {
	switch m.formField {
	case fieldStatus:
		m.formTask.Status = statuses[index]
	case fieldPriority:
		m.formTask.Priority = priorities[index]
	}

	m.selecting = false
}

// ---- タイマーの設定画面 ----

func (m *model) openSettings() {
	m.mode = modeSettings
	m.settings = newSettingsForm(m.pomo.cfg)
}

func (m *model) handleSettingsMode(msg tea.KeyPressMsg) {

	// 文字入力の項目では、カーソル移動と削除を先に処理する
	if v := m.settings.text(m.settings.field); v != nil {
		if applyEditKey(msg.String(), v, &m.settings.tail) {
			return
		}
	}

	switch msg.String() {
	case "enter":
		m.submitSettings()

	case "esc":
		m.mode = modeNormal

	case "tab", "down":
		m.moveSettingsField(1)

	case "shift+tab", "up":
		m.moveSettingsField(-1)

	case "left", "right", "space":
		// 切り替えの項目だけ（文字入力項目の ←/→ は上で処理済み。空白は入力できない）
		switch m.settings.field {
		case setAuto:
			m.settings.auto = !m.settings.auto
		case setMove:
			m.settings.move = !m.settings.move
		}

	default:
		m.appendSettingsText(msg.Text)
	}
}

func (m *model) moveSettingsField(direction int) {
	m.settings.field = settingsField((int(m.settings.field) + direction + settingsFieldCount) % settingsFieldCount)
	m.settings.tail = 0 // 項目を移ったら、カーソルは末尾
}

// 入力中の項目のカーソル位置に文字を挿入（空白は入力できない）
func (m *model) appendSettingsText(text string) {
	v := m.settings.text(m.settings.field)
	if v == nil {
		return
	}

	text = strings.Join(strings.Fields(text), "")

	if text == "" || utf8.RuneCountInString(*v+text) > maxSettingsInput {
		return
	}
	*v = insertAtTail(*v, m.settings.tail, text)
}

// 設定を確定する。誤りがあれば、その項目にカーソルを移して画面内に表示する。
func (m *model) submitSettings() {

	cfg, field, err := m.settings.toConfig()
	if err != nil {
		m.errorMsg = err.Error()
		m.settings.field = field
		m.settings.tail = 0
		return
	}

	wasActive := m.pomo.active()
	m.pomo.applyConfig(cfg)
	m.dueSoon = cfg.dueSoonDays
	m.stored = cfg
	m.mode = modeNormal

	m.notice = "Timer settings saved."
	if wasActive {
		m.notice = "Timer settings saved. The current phase keeps its length."
	}

	// 次回の起動でも使えるよう保存する
	if m.settingsPath != "" {
		if err := savePomoConfig(m.settingsPath, cfg); err != nil {
			m.errorMsg = "Failed to save settings: " + err.Error()
		}
	}
}

// ---- ステータス変更のメニュー（Space） ----

// タスクのステータスを変え、選択もそのタスクに追従させる。変わらなければ false。
func (m *model) setTaskStatus(id int, status task.Status) bool {
	index := slices.IndexFunc(m.tasks, func(t task.Task) bool { return t.ID == id })
	if index < 0 || m.tasks[index].Status == status {
		return false
	}

	m.tasks[index].Status = status
	m.selectTask(id)

	return true
}

func (m *model) handleStatusMenuMode(msg tea.KeyPressMsg) bool {
	count := len(statuses)
	key := msg.String()

	switch key {
	case "up", "k":
		m.selectCursor = max(m.selectCursor-1, 0)

	case "down", "j":
		m.selectCursor = min(m.selectCursor+1, count-1)

	case "enter", "space":
		return m.chooseStatus(m.selectCursor)

	case "esc":
		m.mode = modeNormal

	default:
		// 数字キーで直接選ぶ
		if len(key) == 1 && key[0] >= '1' && int(key[0]-'0') <= count {
			return m.chooseStatus(int(key[0] - '1'))
		}
	}

	return false
}

// 選んだステータスにして、メニューを閉じる。変更があれば true（保存する）。
func (m *model) chooseStatus(index int) bool {
	m.mode = modeNormal

	selected, ok := m.selectedTask()
	if !ok {
		return false
	}

	return m.setTaskStatus(selected.ID, statuses[index])
}

// ---- 並べ替え ----

// ステータスごとのタスク一覧。各列は、現在の並べ替えの基準で並んでいる。
// 画面の表示・カーソル位置・選択はすべてこの並びを基準にする。
func (m model) grouped() map[task.Status][]task.Task {
	grouped := task.GroupByStatus(m.tasks)

	for status := range grouped {
		task.SortTasks(grouped[status], m.sortKey)
	}

	return grouped
}

func (m *model) handleSortMenuMode(msg tea.KeyPressMsg) {
	count := len(task.SortKeys)
	key := msg.String()

	switch key {
	case "up", "k":
		m.selectCursor = max(m.selectCursor-1, 0)

	case "down", "j":
		m.selectCursor = min(m.selectCursor+1, count-1)

	case "enter", "space":
		m.chooseSort(m.selectCursor)

	case "esc":
		m.mode = modeNormal

	default:
		// 数字キーで直接選ぶ
		if len(key) == 1 && key[0] >= '1' && int(key[0]-'0') <= count {
			m.chooseSort(int(key[0] - '1'))
		}
	}
}

func (m *model) chooseSort(index int) {
	m.mode = modeNormal
	m.setSort(task.SortKeys[index])
}

// 並べ替えの基準を変える。選択中のタスクはそのまま選択し続け、設定ファイルにも保存する。
func (m *model) setSort(key task.SortKey) {
	if key == m.sortKey {
		return
	}

	selected, hasSelection := m.selectedTask()

	m.sortKey = key
	m.pomo.cfg.sort = key

	if hasSelection {
		m.selectTask(selected.ID)
	}

	m.notice = "Sorted by " + key.Label() + "."

	if m.settingsPath == "" {
		return
	}

	// 保存するのは「設定ファイルに保存されている内容 + 並べ替え」だけ。
	// 起動オプションで一時的に変えている値（-focus など）は書き込まない。
	stored := m.stored
	if stored.validate() != nil {
		stored = defaultPomoConfig()
	}
	stored.sort = key
	m.stored = stored

	if err := savePomoConfig(m.settingsPath, stored); err != nil {
		m.errorMsg = "Failed to save settings: " + err.Error()
	}
}
