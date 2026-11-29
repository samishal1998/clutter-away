package detect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/samishal1998/clutter-away/internal/model"
)

// Node detects JavaScript / TypeScript projects (npm, pnpm, yarn, bun).
type Node struct{}

func (Node) Ecosystem() model.Ecosystem { return model.Node }

func (Node) Match(d Dir) bool { return d.Has("package.json") }

func (Node) Inspect(d Dir) (string, []*model.Artifact) {
	mgr := nodeManager(d)
	install := mgr + " install"
	build := mgr + " run build"
	auto := "recreated automatically"

	strong, weak := model.Strong, model.Weak
	specs := []spec{
		// Dependencies.
		{"node_modules", true, strong, install},
		{".pnpm-store", true, strong, install},
		{".yarn/cache", true, weak, install}, // tracked when using zero-installs
		{".yarn/unplugged", true, weak, install},
		{".yarn/install-state.gz", false, strong, install},

		// Framework / bundler caches and outputs.
		{".next", true, strong, build},
		{".nuxt", true, strong, build},
		{".svelte-kit", true, strong, build},
		{".turbo", true, strong, auto},
		{".parcel-cache", true, strong, auto},
		{".vite", true, strong, auto},
		{".angular", true, strong, auto},
		{".docusaurus", true, strong, build},
		{".expo", true, strong, auto},
		{".nx/cache", true, strong, auto},
		{".output", true, weak, build},
		{".vercel/output", true, weak, build},
		{".cache", true, weak, auto},

		// Lint / test / type-check caches.
		{".eslintcache", false, strong, auto},
		{".stylelintcache", false, strong, auto},
		{".nyc_output", true, strong, "re-run tests"},
		{"coverage", true, weak, "re-run tests"},
		{"storybook-static", true, weak, "build-storybook"},

		// Generic build outputs: ambiguous names, only safe when gitignored.
		{"dist", true, weak, build},
		{"build", true, weak, build},
		{"out", true, weak, build},
	}
	for name := range d.Entries {
		if strings.HasSuffix(name, ".tsbuildinfo") {
			specs = append(specs, spec{name, false, strong, "tsc --build"})
		}
	}
	return mgr, collect(d.Path, model.Node, specs)
}

// nodeManager reads package.json's "packageManager" field, then falls back to
// lockfiles in this directory or any ancestor (workspace members share the
// root's lockfile), stopping at a git boundary.
func nodeManager(d Dir) string {
	if b, err := os.ReadFile(filepath.Join(d.Path, "package.json")); err == nil {
		var pkg struct {
			PackageManager string `json:"packageManager"`
		}
		if json.Unmarshal(b, &pkg) == nil && pkg.PackageManager != "" {
			name, _, _ := strings.Cut(pkg.PackageManager, "@")
			return name
		}
	}
	locks := []struct{ file, mgr string }{
		{"pnpm-lock.yaml", "pnpm"},
		{"bun.lock", "bun"},
		{"bun.lockb", "bun"},
		{"yarn.lock", "yarn"},
		{"package-lock.json", "npm"},
		{"npm-shrinkwrap.json", "npm"},
	}
	dir := d.Path
	for i := 0; i < 8; i++ {
		for _, l := range locks {
			if _, err := os.Stat(filepath.Join(dir, l.file)); err == nil {
				return l.mgr
			}
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "npm"
}
