package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"learning-go/task"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 設定できる値の上限
const (
	maxPomoDuration  = 24 * time.Hour
	maxCycles        = 12
	maxSettingsInput = 12 // 設定画面の1項目の最大文字数
	maxDueSoon       = 30 // 「期限が近い」の最大日数
)

var (
	errInvalidDuration = errors.New("enter minutes (25) or 25m / 90s / 1h30m")
	errTooLong         = errors.New("must be at most 24h")
)

// 画面で入力した文字列を時間にする。
//
//	"25"    → 25分（数字だけのときは分）
//	"1.5"   → 1分30秒
//	"25m" "90s" "1h30m" → Go の時間表記
func parseDurationInput(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("required")
	}

	var d time.Duration

	if minutes, err := strconv.ParseFloat(s, 64); err == nil {
		// 時間に変換する前に範囲を確認する（inf や巨大な値で桁あふれさせない）
		switch {
		case math.IsNaN(minutes):
			return 0, errInvalidDuration
		case minutes <= 0:
			return 0, errors.New("must be greater than zero")
		case minutes > float64(maxPomoDuration/time.Minute):
			return 0, errTooLong
		}
		d = time.Duration(minutes * float64(time.Minute)).Round(time.Second)
	} else if parsed, err := time.ParseDuration(s); err == nil {
		d = parsed.Round(time.Second)
	} else {
		return 0, errInvalidDuration
	}

	if d <= 0 {
		return 0, errors.New("must be greater than zero")
	}
	if d > maxPomoDuration {
		return 0, errTooLong
	}

	return d, nil
}

// 「期限が近い」とみなす日数（0〜30）
func parseDueSoon(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, errors.New("must be a whole number")
	}
	if n < 0 || n > maxDueSoon {
		return 0, fmt.Errorf("must be between 0 and %d", maxDueSoon)
	}
	return n, nil
}

func parseCycles(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, errors.New("must be a whole number")
	}
	if n < 1 || n > maxCycles {
		return 0, fmt.Errorf("must be between 1 and %d", maxCycles)
	}
	return n, nil
}

// ---- 設定画面の入力状態 ----

type settingsField int

const (
	setFocus settingsField = iota
	setShort
	setLong
	setCycles
	setAuto
	setMove
	setSoon
)

const settingsFieldCount = int(setSoon) + 1

type settingsForm struct {
	field  settingsField
	tail   int       // 入力中の項目のカーソル位置（カーソルより右の文字数。0 なら末尾）
	values [4]string // focus, short, long, cycles（入力中の文字列）
	soon   string    // 期限が近い日数（入力中の文字列）
	auto   bool
	move   bool

	// この画面では変更しない設定（保存するときにそのまま引き継ぐ）
	sort task.SortKey
}

// 文字入力ができる項目か（自動開始・自動移動は切り替え）
func (f settingsForm) isText() bool {
	return f.field <= setCycles || f.field == setSoon
}

// 文字入力の項目の入力中の文字列。切り替えの項目では nil。
func (f *settingsForm) text(field settingsField) *string {
	switch {
	case field <= setCycles:
		return &f.values[field]
	case field == setSoon:
		return &f.soon
	}
	return nil
}

// 現在の設定から入力状態を作る
func newSettingsForm(cfg pomoConfig) settingsForm {
	return settingsForm{
		values: [4]string{
			formatDuration(cfg.focus),
			formatDuration(cfg.shortBreak),
			formatDuration(cfg.longBreak),
			strconv.Itoa(cfg.cycles),
		},
		soon: strconv.Itoa(cfg.dueSoonDays),
		auto: cfg.auto,
		move: cfg.moveOnStart,
		sort: cfg.sort,
	}
}

var settingsNames = [...]string{"Focus", "Short break", "Long break", "Cycles", "Auto-start", "Auto-move", "Due soon"}

// 入力内容を設定に変換する。誤りがあれば、その項目と内容を返す。
func (f settingsForm) toConfig() (pomoConfig, settingsField, error) {
	var cfg pomoConfig

	durations := []struct {
		field settingsField
		dst   *time.Duration
	}{
		{setFocus, &cfg.focus},
		{setShort, &cfg.shortBreak},
		{setLong, &cfg.longBreak},
	}

	for _, d := range durations {
		v, err := parseDurationInput(f.values[d.field])
		if err != nil {
			return pomoConfig{}, d.field, fmt.Errorf("%s: %w", settingsNames[d.field], err)
		}
		*d.dst = v
	}

	cycles, err := parseCycles(f.values[setCycles])
	if err != nil {
		return pomoConfig{}, setCycles, fmt.Errorf("%s: %w", settingsNames[setCycles], err)
	}
	cfg.cycles = cycles
	soon, err := parseDueSoon(f.soon)
	if err != nil {
		return pomoConfig{}, setSoon, fmt.Errorf("%s: %w", settingsNames[setSoon], err)
	}
	cfg.dueSoonDays = soon

	cfg.auto = f.auto
	cfg.moveOnStart = f.move
	cfg.sort = f.sort

	return cfg, 0, nil
}

// ---- 起動オプションとの合成 ----

// 優先順位：既定値 < 保存済みの設定 < 起動オプション（明示したものだけ）
func buildConfig(saved, flags pomoConfig, explicit map[string]bool) pomoConfig {
	cfg := saved

	if explicit["focus"] {
		cfg.focus = flags.focus
	}
	if explicit["short"] {
		cfg.shortBreak = flags.shortBreak
	}
	if explicit["long"] {
		cfg.longBreak = flags.longBreak
	}
	if explicit["cycles"] {
		cfg.cycles = flags.cycles
	}
	if explicit["auto"] {
		cfg.auto = flags.auto
	}
	if explicit["auto-move"] {
		cfg.moveOnStart = flags.moveOnStart
	}
	if explicit["due-soon"] {
		cfg.dueSoonDays = flags.dueSoonDays
	}
	if explicit["sort"] {
		cfg.sort = flags.sort
	}

	return cfg
}

// ---- 保存・読み込み ----

// 設定ファイルの形式（手で編集しやすいよう、時間は "25m" のような文字列）
type pomoConfigFile struct {
	Focus  string `json:"focus"`
	Short  string `json:"short"`
	Long   string `json:"long"`
	Cycles int    `json:"cycles"`
	Auto   bool   `json:"auto"`

	// 集中を始めたタスクを「処理中」へ移すか
	MoveOnStart bool `json:"move_on_start"`

	// 期限が近いタスクを強調する日数と、並べ替えの基準
	DueSoonDays int    `json:"due_soon_days"`
	Sort        string `json:"sort"`
}

// 設定の読み込み。ファイルが無い・空なら base をそのまま返す。
// ファイルに無い項目は base の値になる。
func loadPomoConfig(path string, base pomoConfig) (pomoConfig, error) {

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return base, nil
		}
		return base, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return base, nil
	}

	file := pomoConfigFile{
		Focus:  formatDuration(base.focus),
		Short:  formatDuration(base.shortBreak),
		Long:   formatDuration(base.longBreak),
		Cycles: base.cycles,
		Auto:   base.auto,

		MoveOnStart: base.moveOnStart,

		DueSoonDays: base.dueSoonDays,
		Sort:        string(base.sort),
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return base, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}

	form := settingsForm{
		values: [4]string{file.Focus, file.Short, file.Long, strconv.Itoa(file.Cycles)},
		soon:   strconv.Itoa(file.DueSoonDays),
		auto:   file.Auto,
		move:   file.MoveOnStart,
	}

	// sort が空・無いときは「指定なし」として、既存の値のままにする
	form.sort = base.sort
	if strings.TrimSpace(file.Sort) != "" {
		sortKey, ok := task.ParseSortKey(file.Sort)
		if !ok {
			return base, fmt.Errorf("%s: invalid setting (sort: unknown %q)", path, file.Sort)
		}
		form.sort = sortKey
	}

	cfg, _, err := form.toConfig()
	if err != nil {
		return base, fmt.Errorf("%s: invalid setting (%s)", path, strings.ToLower(err.Error()))
	}

	return cfg, nil
}

// 設定の保存
func savePomoConfig(path string, cfg pomoConfig) error {

	data, err := json.MarshalIndent(pomoConfigFile{
		Focus:  formatDuration(cfg.focus),
		Short:  formatDuration(cfg.shortBreak),
		Long:   formatDuration(cfg.longBreak),
		Cycles: cfg.cycles,
		Auto:   cfg.auto,

		MoveOnStart: cfg.moveOnStart,

		DueSoonDays: cfg.dueSoonDays,
		Sort:        string(cfg.sort),
	}, "", "  ")
	if err != nil {
		return err
	}

	// 初回は保存先のディレクトリが無いので作る
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return writeFileAtomic(path, data)
}
