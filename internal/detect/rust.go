package detect

import (
	"os"
	"path/filepath"

	"github.com/samishal1998/clutter-away/internal/model"
)

// Rust detects Cargo crates and workspaces.
type Rust struct{}

func (Rust) Ecosystem() model.Ecosystem { return model.Rust }

func (Rust) Match(d Dir) bool { return d.Has("Cargo.toml") }

func (Rust) Inspect(d Dir) (string, []*model.Artifact) {
	arts := collect(d.Path, model.Rust, []spec{
		{"target", true, model.Weak, "cargo build"},
	})
	// Cargo stamps its target dir; if the stamp is there the name is no
	// longer ambiguous.
	for _, a := range arts {
		if isCargoTarget(a.Path) {
			a.Confidence = model.Strong
		}
	}
	return "cargo", arts
}

func isCargoTarget(dir string) bool {
	for _, marker := range []string{"CACHEDIR.TAG", ".rustc_info.json", "debug/.cargo-lock", "release/.cargo-lock"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}
