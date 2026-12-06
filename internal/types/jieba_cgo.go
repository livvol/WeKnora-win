//go:build cgo

package types

import (
	"os"
	"path/filepath"

	"github.com/yanyiwu/gojieba"
)

// Jieba is a global instance of Chinese text segmentation tool.
var Jieba = newJieba()

func newJieba() *gojieba.Jieba {
	dictDir := os.Getenv("JIEBA_DICT_DIR")
	if dictDir == "" {
		dictDir = bundledDictDir()
		if dictDir == "" || !jiebaDictsExist(dictDir) {
			return gojieba.NewJieba()
		}
	}

	return gojieba.NewJieba(
		filepath.Join(dictDir, "jieba.dict.utf8"),
		filepath.Join(dictDir, "hmm_model.utf8"),
		filepath.Join(dictDir, "user.dict.utf8"),
		filepath.Join(dictDir, "idf.utf8"),
		filepath.Join(dictDir, "stop_words.utf8"),
	)
}

// bundledDictDir returns the directory that may hold the jieba dictionaries
// shipped next to the executable. gojieba's default path is derived from the
// build machine's Go module cache via runtime.Caller, which does not exist on
// end-user machines; the Windows release bundles the dictionaries in a `dict/`
// folder beside the exe so newJieba can find them without an env var.
func bundledDictDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "dict")
}

func jiebaDictsExist(dir string) bool {
	for _, name := range []string{
		"jieba.dict.utf8",
		"hmm_model.utf8",
		"user.dict.utf8",
		"idf.utf8",
		"stop_words.utf8",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}
