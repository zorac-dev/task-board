package main

import (
	"errors"
	"fmt"
	"learning-go/task"
	"time"

	tea "charm.land/bubbletea/v2"
)

// ---- 設定 ----

type pomoConfig struct {
	focus       time.Duration // 集中
	shortBreak  time.Duration // 短い休憩
	longBreak   time.Duration // 長い休憩
	cycles      int           // 長い休憩までの集中回数
	auto        bool          // 次のフェーズを自動で開始するか
	moveOnStart bool          // 集中を始めたタスクを「処理中」へ移すか

	// タイマー以外の表示の設定（同じ設定ファイルに保存する）
	dueSoonDays int          // 期限が何日以内なら「近い」として強調するか（0 = 今日・期限切れだけ）
	sort        task.SortKey // 各列の並べ替えの基準
}

func defaultPomoConfig() pomoConfig {
	return pomoConfig{
		focus:      25 * time.Minute,
		shortBreak: 5 * time.Minute,
		longBreak:  15 * time.Minute,
		cycles:     4,

		moveOnStart: true,

		dueSoonDays: 3,
		sort:        task.SortManual,
	}
}

func (c pomoConfig) validate() error {
	for _, d := range []time.Duration{c.focus, c.shortBreak, c.longBreak} {
		if d <= 0 {
			return errors.New("durations must be greater than zero")
		}
		if d > maxPomoDuration {
			return errors.New("durations must be at most 24h")
		}
	}
	if c.cycles < 1 || c.cycles > maxCycles {
		return fmt.Errorf("cycles must be between 1 and %d", maxCycles)
	}
	if c.dueSoonDays < 0 || c.dueSoonDays > maxDueSoon {
		return fmt.Errorf("due-soon must be between 0 and %d days", maxDueSoon)
	}
	if !c.sort.Valid() {
		return fmt.Errorf("unknown sort %q (use manual, priority, due or title)", c.sort)
	}
	return nil
}

func (c pomoConfig) duration(p pomoPhase) time.Duration {
	switch p {
	case phaseShortBreak:
		return c.shortBreak
	case phaseLongBreak:
		return c.longBreak
	}
	return c.focus
}

// ---- フェーズ・状態 ----

type pomoPhase int

const (
	phaseFocus pomoPhase = iota
	phaseShortBreak
	phaseLongBreak
)

func (p pomoPhase) String() string {
	switch p {
	case phaseShortBreak:
		return "SHORT BREAK"
	case phaseLongBreak:
		return "LONG BREAK"
	}
	return "FOCUS"
}

type pomoState int

const (
	pomoIdle    pomoState = iota // 開始前（フェーズが切り替わった直後も含む）
	pomoRunning                  // カウントダウン中
	pomoPaused                   // 一時停止中
)

func (s pomoState) String() string {
	switch s {
	case pomoRunning:
		return "RUNNING"
	case pomoPaused:
		return "PAUSED"
	}
	return "READY"
}

// tick を処理した結果、何が起きたか
type pomoEvent int

const (
	pomoNone      pomoEvent = iota
	pomoFocusDone           // 集中をやり切った
	pomoBreakDone           // 休憩が終わった
)

// ---- タイマー本体 ----

// 画面更新の間隔。残り時間は終了予定時刻との差で計算するので、
// tick が多少遅れても表示はずれない。
const pomoTickInterval = 200 * time.Millisecond

// tick メッセージ。gen は「どの開始・再開に属する tick か」を表す。
type pomoTickMsg struct{ gen int }

func pomoTick(gen int) tea.Cmd {
	return tea.Tick(pomoTickInterval, func(time.Time) tea.Msg {
		return pomoTickMsg{gen: gen}
	})
}

// 終了音（ターミナルのベル）
func bell() tea.Cmd {
	return tea.Raw("\a")
}

type pomodoro struct {
	cfg pomoConfig

	phase     pomoPhase
	state     pomoState
	endsAt    time.Time     // running のときの終了予定時刻
	remaining time.Duration // running 以外のときの残り時間
	gen       int           // tick の世代（古い tick を無視するために使う）
	cycleDone int           // 現在のサイクルで完了した集中回数
	taskID    int           // 紐づけているタスクのID（0 = なし）

	now func() time.Time // 現在時刻（テストで差し替える）
}

func newPomodoro(cfg pomoConfig) pomodoro {
	return pomodoro{
		cfg:       cfg,
		remaining: cfg.focus,
		now:       time.Now,
	}
}

func (p pomodoro) clock() time.Time {
	if p.now == nil {
		return time.Now()
	}
	return p.now()
}

// 残り時間
func (p pomodoro) timeLeft() time.Duration {
	if p.state == pomoRunning {
		return max(p.endsAt.Sub(p.clock()), 0)
	}
	return p.remaining
}

// 開始前以外（実行中・一時停止中）か
func (p pomodoro) active() bool {
	return p.state != pomoIdle
}

// 開始・一時停止の切り替え。
// 開始前の集中フェーズから始めるときは、指定したタスクに紐づける。
// 一時停止からの再開では、紐づけを変えない。
func (p *pomodoro) toggle(taskID int) tea.Cmd {
	switch p.state {
	case pomoRunning:
		p.pause()
		return nil
	case pomoIdle:
		if p.phase == phaseFocus {
			p.taskID = taskID
		}
	}
	return p.start()
}

// 設定を変更する。
//   - 開始前なら、現在のフェーズの長さにすぐ反映する
//   - 実行中・一時停止中のカウントダウンは変えない（次のフェーズから新しい長さになる）
func (p *pomodoro) applyConfig(cfg pomoConfig) {
	p.cfg = cfg

	if p.state == pomoIdle {
		p.remaining = cfg.duration(p.phase)
	}
}

// 現在のフェーズを最初からやり直す（紐づけも解除）
func (p *pomodoro) reset() {
	p.state = pomoIdle
	p.remaining = p.cfg.duration(p.phase)
	p.taskID = 0
	p.gen++
}

// 次のフェーズへスキップ（集中の記録は付かない）
func (p *pomodoro) skip() tea.Cmd {
	wasRunning := p.state == pomoRunning
	p.advance()
	if p.cfg.auto && wasRunning {
		return p.start()
	}
	return nil
}

// tick を処理する
func (p *pomodoro) handleTick(msg pomoTickMsg) (tea.Cmd, pomoEvent) {

	// 一時停止・リセット・フェーズ切り替えより前に発行された tick は無視する
	// （無視しないと、一時停止→すぐ再開で tick が二重に走り続けてしまう）
	if msg.gen != p.gen || p.state != pomoRunning {
		return nil, pomoNone
	}

	if p.timeLeft() > 0 {
		return pomoTick(p.gen), pomoNone
	}

	// 時間切れ
	event := pomoBreakDone
	if p.phase == phaseFocus {
		event = pomoFocusDone
		p.cycleDone++
	}

	p.advance()

	cmds := []tea.Cmd{bell()}
	if p.cfg.auto {
		cmds = append(cmds, p.start())
	}

	return tea.Batch(cmds...), event
}

// 次のフェーズへ進める（開始前の状態になる）
func (p *pomodoro) advance() {
	switch p.phase {
	case phaseFocus:
		// 規定回数の集中を終えたら長い休憩
		if p.cycleDone >= p.cfg.cycles {
			p.phase = phaseLongBreak
		} else {
			p.phase = phaseShortBreak
		}
	case phaseShortBreak:
		p.phase = phaseFocus
	case phaseLongBreak:
		p.phase = phaseFocus
		p.cycleDone = 0
	}

	p.state = pomoIdle
	p.remaining = p.cfg.duration(p.phase)
	p.gen++
}

// カウントダウンを開始（再開）する
func (p *pomodoro) start() tea.Cmd {
	p.state = pomoRunning
	p.endsAt = p.clock().Add(p.remaining)
	p.gen++
	return pomoTick(p.gen)
}

// 一時停止する
func (p *pomodoro) pause() {
	p.remaining = max(p.endsAt.Sub(p.clock()), 0)
	p.state = pomoPaused
	p.gen++
}
