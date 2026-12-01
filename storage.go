package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"learning-go/task"
	"os"
	"path/filepath"
)

// ファイル読み込み
func loadTasks(path string) ([]task.Task, error) {

	data, err := os.ReadFile(path)
	if err != nil {
		// ファイルが存在しない場合
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		// その他のエラー処理
		return nil, err
	}

	// 空ファイルはタスク無しとして扱う
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}

	//JSONをtaskに変換
	var tasks []task.Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		// 壊れたファイルを空データで上書きしないよう、エラーとして返す
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}

	// 不正なステータス・重複IDなどを補正
	return task.Normalize(tasks), nil
}

// ファイル書き込み
//
// 一時ファイルに書いてからリネームするため、書き込み途中でアプリが
// 落ちても tasks.json が壊れない。
func saveTasks(path string, tasks []task.Task) error {

	// nilのままだと "null" が書かれてしまうので空配列にする
	if tasks == nil {
		tasks = []task.Task{}
	}

	//taskを JSONに変換
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}

	return writeFileAtomic(path, data)
}

// 一時ファイルに書いてからリネームして保存する（途中で落ちても元のファイルが壊れない）
func writeFileAtomic(path string, data []byte) error {
	// 同じディレクトリに一時ファイルを作成（rename は同一ファイルシステム内でのみ確実）
	tmp, err := os.CreateTemp(filepath.Dir(path), ".write-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	// どこかで失敗したら一時ファイルを片付ける（成功時は rename 済みなので失敗しても無害）
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp は 0600 で作るため、従来どおり 0644 に揃える
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}

	return os.Rename(tmpName, path)
}
