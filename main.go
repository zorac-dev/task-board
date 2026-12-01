package main

import (
	"flag"
	"fmt"
	"learning-go/task"
	"log"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	// 保存先ファイル（-f で変更可能）
	path := flag.String("f", defaultTasksPath(), "path to the tasks file")

	// ポモドーロの設定。優先順位は「既定値 < 保存済みの設定 < 起動オプション」。
	// 起動オプションは、指定したものだけが保存済みの設定を上書きする。
	flagCfg := defaultPomoConfig()
	settingsPath := flag.String("settings", defaultSettingsPath(), "path to the timer settings file")
	flag.BoolVar(&flagCfg.moveOnStart, "auto-move", flagCfg.moveOnStart, "move the task to In progress when a focus starts")
	flag.IntVar(&flagCfg.dueSoonDays, "due-soon", flagCfg.dueSoonDays, "highlight tasks due within this many days")
	sortFlag := flag.String("sort", string(flagCfg.sort), "task order in each column: manual, priority, due or title")
	flag.DurationVar(&flagCfg.focus, "focus", flagCfg.focus, "pomodoro focus duration (e.g. 25m, 90s)")
	flag.DurationVar(&flagCfg.shortBreak, "short", flagCfg.shortBreak, "pomodoro short break duration")
	flag.DurationVar(&flagCfg.longBreak, "long", flagCfg.longBreak, "pomodoro long break duration")
	flag.IntVar(&flagCfg.cycles, "cycles", flagCfg.cycles, "focus sessions before a long break")
	flag.BoolVar(&flagCfg.auto, "auto", flagCfg.auto, "start the next pomodoro phase automatically")

	flag.Parse()

	explicit := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	// 以前の版が設定を保存していた場所からの、1回きりの引き継ぎ
	loadPath := pickSettingsLoadPath(*settingsPath, explicit["settings"], legacySettingsPath())

	saved, err := loadPomoConfig(loadPath, defaultPomoConfig())
	if err != nil {
		log.Fatal(err)
	}

	if explicit["sort"] {
		key, ok := task.ParseSortKey(*sortFlag)
		if !ok {
			fmt.Fprintf(os.Stderr, "error: unknown sort %q (use manual, priority, due or title)\n", *sortFlag)
			os.Exit(2)
		}
		flagCfg.sort = key
	}

	cfg := buildConfig(saved, flagCfg, explicit)
	if err := cfg.validate(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	// ファイルからタスク読み込む
	tasks, err := loadTasks(*path)
	if err != nil {
		log.Fatal(err)
	}

	p := tea.NewProgram(model{
		tasks:        tasks,
		path:         *path,
		nextID:       task.NextID(tasks), // IDの最大値+1をセット
		pomo:         newPomodoro(cfg),
		sortKey:      cfg.sort,
		dueSoon:      cfg.dueSoonDays,
		stored:       saved,
		settingsPath: *settingsPath,
	})

	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
}
