package fsutil

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
)

// Size walks path and sums regular file sizes. A path that does not exist
// has size 0.
func Size(ctx context.Context, path string) (int64, error) {
	path = Expand(path)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}

	var total int64
	err = filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// Skip unreadable entries rather than failing the whole walk.
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	// WalkDir only surfaces the context error here (walk errors are
	// swallowed above). A cancelled walk must not return its partial
	// total as a legitimate size.
	if err != nil {
		return 0, err
	}
	return total, nil
}
