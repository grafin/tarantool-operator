//go:build matrix

package harness

import (
	"path/filepath"
	"runtime"
)

func kitRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func KitRoot() string { return kitRoot() }

func valuesDir(p Product) string {
	if filepath.IsAbs(p.ValuesDir) {
		return p.ValuesDir
	}
	return filepath.Join(kitRoot(), p.ValuesDir)
}

func valuesFile(p Product, name string) string {
	return filepath.Join(valuesDir(p), name)
}

func chartsDir() string {
	return filepath.Join(kitRoot(), "test", "matrix", "charts")
}
