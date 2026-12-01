package main

import (
	"os"
	"path/filepath"
	"strings"
)

// データ（tasks.json・settings.json）の既定の保存先は、プログラム（実行ファイル）と同じ場所。
//
// ただし `go run .` のときは、実行ファイルが一時ディレクトリ（go-build...）に作られて
// 終了時に消えてしまうため、作業ディレクトリ（通常はソースのあるディレクトリ）を使う。
func dataDir() string {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	return dataDirFor(exe, cwd)
}

// 実行ファイルのパスと作業ディレクトリから、保存先のディレクトリを決める
func dataDirFor(exe, cwd string) string {
	if exe == "" {
		return cwd
	}

	// シンボリックリンク経由で起動されても、実体のある場所を使う
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	if isGoRunPath(exe) {
		return cwd
	}

	return filepath.Dir(exe)
}

// `go run` が作る一時的な実行ファイルのパスか。
// 一時ディレクトリの名前は「go-build + 数字」（例: go-build1234567890）。
// 利用者が付けた "go-builder" のような名前を誤って判定しないよう、数字だけが続くものに限る。
func isGoRunPath(p string) bool {
	for _, elem := range strings.Split(filepath.ToSlash(p), "/") {
		rest, found := strings.CutPrefix(elem, "go-build")
		if !found || rest == "" {
			continue
		}
		if strings.Trim(rest, "0123456789") == "" {
			return true
		}
	}
	return false
}

func defaultTasksPath() string {
	return filepath.Join(dataDir(), "tasks.json")
}

func defaultSettingsPath() string {
	return filepath.Join(dataDir(), "settings.json")
}

// 以前の版の設定ファイルの場所（ユーザーの設定ディレクトリ配下）
func legacySettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "taskboard", "settings.json")
}

// 設定を読み込むファイルを選ぶ。
// 場所を指定しておらず、既定の場所にまだ無く、以前の場所にあるときだけ以前の場所から読む
// （保存は常に既定の場所へ行われるので、読み込みは1回きりの引き継ぎになる）。
func pickSettingsLoadPath(path string, explicit bool, legacy string) string {
	if explicit || legacy == "" {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return path
}
