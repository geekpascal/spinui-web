package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// removeAllBestEffort deletes a file or directory tree. Windows often fails
// the first os.RemoveAll on a project because .git objects are read-only or a
// just-stopped process still has a handle; chmod and retry covers that.
func removeAllBestEffort(path string) error {
	var last error
	for i := 0; i < 5; i++ {
		last = os.RemoveAll(path)
		if last == nil {
			if _, err := os.Stat(path); os.IsNotExist(err) {
				return nil
			}
		}
		_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			mode := os.FileMode(0o666)
			if d.IsDir() {
				mode = 0o777
			}
			_ = os.Chmod(p, mode)
			return nil
		})
		time.Sleep(time.Duration(60*(i+1)) * time.Millisecond)
	}
	return last
}
