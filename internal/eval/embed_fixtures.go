package eval

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/naveenachyuta/simple-factory/assets"
)

// MaterializeFixtures copies embedded eval/fixtures into destDir/fixtures.
func MaterializeFixtures(destDir string) (string, error) {
	fixOut := filepath.Join(destDir, "fixtures")
	const root = "eval/fixtures"
	err := fs.WalkDir(assets.Eval, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path.Clean(p) == root {
			return os.MkdirAll(fixOut, 0o755)
		}
		rel := strings.TrimPrefix(p, root+"/")
		out := filepath.Join(fixOut, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		data, err := fs.ReadFile(assets.Eval, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
	return fixOut, err
}
