package main

import (
	"learning-go/task"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDurationInput(t *testing.T) {
	tests := []struct {
		in      string
		want    time.Duration
		wantErr string // 空なら成功を期待
	}{
		{"25", 25 * time.Minute, ""}, // 数字だけは分
		{" 25 ", 25 * time.Minute, ""},
		{"1.5", 90 * time.Second, ""},
		{"0.5", 30 * time.Second, ""},
		{"25m", 25 * time.Minute, ""},
		{"90s", 90 * time.Second, ""},
		{"1h30m", 90 * time.Minute, ""},
		{"1m30s", 90 * time.Second, ""},
		{"1440", 24 * time.Hour, ""}, // 上限ちょうど
		{"24h", 24 * time.Hour, ""},

		{"", 0, "required"},
		{"   ", 0, "required"},
		{"abc", 0, "enter minutes"},
		{"25 minutes", 0, "enter minutes"},
		{"NaN", 0, "enter minutes"},
		{"0", 0, "greater than zero"},
		{"-5", 0, "greater than zero"},
		{"-inf", 0, "greater than zero"},
		{"0.001", 0, "greater than zero"}, // 秒に丸めると 0
		{"0s", 0, "greater than zero"},
		{"-1m", 0, "greater than zero"},
		{"1441", 0, "at most 24h"},
		{"25h", 0, "at most 24h"},
		{"inf", 0, "at most 24h"},
		{"1e20", 0, "at most 24h"},
	}

	for _, tt := range tests {
		got, err := parseDurationInput(tt.in)

		if tt.wantErr == "" {
			if err != nil || got != tt.want {
				t.Errorf("%q: got=%v err=%v, want=%v", tt.in, got, err, tt.want)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("%q: err=%v, want error containing %q", tt.in, err, tt.wantErr)
		}
	}
}

func TestParseCycles(t *testing.T) {
	for in, want := range map[string]int{"1": 1, "4": 4, " 12 ": 12} {
		if got, err := parseCycles(in); err != nil || got != want {
			t.Errorf("%q: got=%d err=%v", in, got, err)
		}
	}
	for _, in := range []string{"", "0", "13", "-1", "x", "3.5", "1e1"} {
		if _, err := parseCycles(in); err == nil {
			t.Errorf("%q: エラーを期待しました", in)
		}
	}
}

func TestSettingsFormRoundTrip(t *testing.T) {
	configs := []pomoConfig{
		defaultPomoConfig(),
		{focus: 90 * time.Second, shortBreak: 10 * time.Second, longBreak: 24 * time.Hour, cycles: 12, auto: true},
		{focus: 50 * time.Minute, shortBreak: 7 * time.Minute, longBreak: 20*time.Minute + 30*time.Second, cycles: 1},
	}

	for _, cfg := range configs {
		got, _, err := newSettingsForm(cfg).toConfig()
		if err != nil || got != cfg {
			t.Errorf("往復で変わりました: got=%+v err=%v, want=%+v", got, err, cfg)
		}
	}
}

func TestSettingsFormReportsFirstBadField(t *testing.T) {
	form := newSettingsForm(defaultPomoConfig())
	form.values[setShort] = "abc"
	form.values[setCycles] = "0" // こちらも誤りだが、先に見つかった項目を返す

	_, field, err := form.toConfig()
	if field != setShort || err == nil || !strings.HasPrefix(err.Error(), "Short break: ") {
		t.Errorf("field=%v err=%v", field, err)
	}

	form.values[setShort] = "5"
	_, field, err = form.toConfig()
	if field != setCycles || err == nil || !strings.HasPrefix(err.Error(), "Cycles: ") {
		t.Errorf("field=%v err=%v", field, err)
	}
}

func TestPomoConfigValidateUpperBounds(t *testing.T) {
	cfg := defaultPomoConfig()
	cfg.focus = 25 * time.Hour
	if cfg.validate() == nil {
		t.Error("24時間を超える集中は不正のはず")
	}

	cfg = defaultPomoConfig()
	cfg.cycles = maxCycles + 1
	if cfg.validate() == nil {
		t.Error("上限を超えるサイクル数は不正のはず")
	}

	cfg.cycles = maxCycles
	if err := cfg.validate(); err != nil {
		t.Errorf("上限ちょうどは有効のはず: %v", err)
	}
}

// ---- 起動オプションとの優先順位 ----

func TestBuildConfigPrecedence(t *testing.T) {
	saved := pomoConfig{focus: 50 * time.Minute, shortBreak: 10 * time.Minute, longBreak: 30 * time.Minute, cycles: 3, auto: true}
	flags := defaultPomoConfig() // 起動オプションの既定値（ユーザーは指定していない）

	// 何も指定していなければ、保存済みの設定がそのまま使われる
	if got := buildConfig(saved, flags, map[string]bool{}); got != saved {
		t.Errorf("保存済みの設定が使われていません: %+v", got)
	}

	// 指定した項目だけが上書きされる
	flags.focus = 10 * time.Second
	flags.auto = false
	got := buildConfig(saved, flags, map[string]bool{"focus": true, "auto": true})

	want := saved
	want.focus = 10 * time.Second
	want.auto = false // 明示した false も、保存済みの true を上書きする
	if got != want {
		t.Errorf("got=%+v\nwant=%+v", got, want)
	}

	// 全部指定
	all := map[string]bool{"focus": true, "short": true, "long": true, "cycles": true, "auto": true}
	flags = pomoConfig{focus: time.Minute, shortBreak: 2 * time.Minute, longBreak: 3 * time.Minute, cycles: 2}
	if got := buildConfig(saved, flags, all); got != flags {
		t.Errorf("全て指定したら起動オプションの値になるはず: %+v", got)
	}
}

// ---- 保存・読み込み ----

func TestSaveAndLoadPomoConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "dir", "settings.json") // ディレクトリはまだ無い

	cfg := pomoConfig{focus: 50 * time.Minute, shortBreak: 90 * time.Second, longBreak: 20 * time.Minute, cycles: 3, auto: true,
		dueSoonDays: 5, sort: task.SortDue}
	if err := savePomoConfig(path, cfg); err != nil {
		t.Fatalf("保存に失敗しました: %v", err)
	}

	got, err := loadPomoConfig(path, defaultPomoConfig())
	if err != nil || got != cfg {
		t.Fatalf("往復で変わりました: got=%+v err=%v", got, err)
	}

	// 手で編集しやすい形式で保存されている
	data, _ := os.ReadFile(path)
	for _, want := range []string{`"focus": "50m"`, `"short": "1m30s"`, `"long": "20m"`, `"cycles": 3`, `"auto": true`, `"due_soon_days": 5`, `"sort": "due"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%s が含まれていません:\n%s", want, data)
		}
	}

	// 一時ファイルが残っていない
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("ディレクトリ内が想定外です: %v", entries)
	}
}

func TestLoadPomoConfigEdgeCases(t *testing.T) {
	dir := t.TempDir()
	base := pomoConfig{focus: 30 * time.Minute, shortBreak: 6 * time.Minute, longBreak: 18 * time.Minute, cycles: 5}

	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("ファイルが無ければ base", func(t *testing.T) {
		got, err := loadPomoConfig(filepath.Join(dir, "none.json"), base)
		if err != nil || got != base {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	})

	t.Run("空ファイルは base", func(t *testing.T) {
		got, err := loadPomoConfig(write("empty.json", " \n"), base)
		if err != nil || got != base {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	})

	t.Run("書かれていない項目は base の値", func(t *testing.T) {
		got, err := loadPomoConfig(write("partial.json", `{"focus": "45m"}`), base)
		want := base
		want.focus = 45 * time.Minute
		if err != nil || got != want {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	})

	t.Run("書かれていない集中の長さも base の値", func(t *testing.T) {
		got, err := loadPomoConfig(write("nofocus.json", `{"short": "8m", "auto": true}`), base)
		want := base
		want.shortBreak = 8 * time.Minute
		want.auto = true
		if err != nil || got != want {
			t.Fatalf("got=%+v err=%v\nwant=%+v", got, err, want)
		}
	})

	t.Run("数字だけの時間は分", func(t *testing.T) {
		got, err := loadPomoConfig(write("minutes.json", `{"focus": "40"}`), base)
		if err != nil || got.focus != 40*time.Minute {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	})

	t.Run("壊れたJSONはエラー（上書きしない）", func(t *testing.T) {
		p := write("broken.json", "{oops")
		if _, err := loadPomoConfig(p, base); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
			t.Fatalf("err=%v", err)
		}
		if data, _ := os.ReadFile(p); string(data) != "{oops" {
			t.Fatal("壊れたファイルが書き換えられました")
		}
	})

	t.Run("不正な値はエラー", func(t *testing.T) {
		for _, content := range []string{
			`{"focus": "abc"}`, `{"focus": "0"}`, `{"short": "25h"}`, `{"cycles": 0}`, `{"cycles": 99}`,
		} {
			_, err := loadPomoConfig(write("bad.json", content), base)
			if err == nil || !strings.Contains(err.Error(), "invalid setting") {
				t.Errorf("%s: err=%v", content, err)
			}
		}
	})
}

// ---- タイマーへの適用 ----

func TestApplyConfig(t *testing.T) {
	newCfg := pomoConfig{focus: 50 * time.Minute, shortBreak: 7 * time.Minute, longBreak: 20 * time.Minute, cycles: 3}

	t.Run("開始前の集中は、すぐ新しい長さになる", func(t *testing.T) {
		p := newPomodoro(defaultPomoConfig())
		p.applyConfig(newCfg)
		if p.timeLeft() != 50*time.Minute || p.cfg != newCfg {
			t.Fatalf("left=%v", p.timeLeft())
		}
	})

	t.Run("開始前の休憩は、休憩の長さになる", func(t *testing.T) {
		p := newPomodoro(defaultPomoConfig())
		p.phase, p.remaining = phaseShortBreak, 5*time.Minute
		p.applyConfig(newCfg)
		if p.timeLeft() != 7*time.Minute {
			t.Fatalf("left=%v", p.timeLeft())
		}
	})

	t.Run("実行中のカウントダウンは変わらない", func(t *testing.T) {
		clock := &fakeClock{t: time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)}
		p := newPomodoro(defaultPomoConfig())
		p.now = clock.now
		p.start()
		clock.advance(5 * time.Minute)

		p.applyConfig(newCfg)
		if p.timeLeft() != 20*time.Minute || p.state != pomoRunning {
			t.Fatalf("left=%v state=%v", p.timeLeft(), p.state)
		}
	})

	t.Run("一時停止中の残り時間は変わらない", func(t *testing.T) {
		clock := &fakeClock{t: time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)}
		p := newPomodoro(defaultPomoConfig())
		p.now = clock.now
		p.start()
		clock.advance(5 * time.Minute)
		p.pause()

		p.applyConfig(newCfg)
		if p.timeLeft() != 20*time.Minute || p.state != pomoPaused {
			t.Fatalf("left=%v state=%v", p.timeLeft(), p.state)
		}
	})
}
