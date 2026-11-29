// Package detect recognises projects by their manifests and lists the build
// artifacts and caches each ecosystem leaves behind.
package detect

import (
	"os"
	"path/filepath"

	"github.com/samishal1998/clutter-away/internal/model"
)

// Dir is a snapshot of one directory handed to detectors.
type Dir struct {
	Path    string
	Entries map[string]os.DirEntry
}

func (d Dir) Has(name string) bool { _, ok := d.Entries[name]; return ok }

// Detector recognises one ecosystem.
type Detector interface {
	Ecosystem() model.Ecosystem
	// Match reports whether dir is a project root for this ecosystem.
	Match(d Dir) bool
	// Inspect returns the package manager and the artifacts that exist.
	Inspect(d Dir) (manager string, artifacts []*model.Artifact)
}

// All returns every built-in detector.
func All() []Detector { return []Detector{Node{}, Rust{}} }

// ByName filters detectors by ecosystem name; empty means all.
func ByName(names []string) []Detector {
	if len(names) == 0 {
		return All()
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []Detector
	for _, d := range All() {
		if want[string(d.Ecosystem())] {
			out = append(out, d)
		}
	}
	return out
}

// spec describes a candidate artifact relative to a project root.
type spec struct {
	rel        string
	dir        bool
	confidence model.Confidence
	regenerate string
}

// collect turns specs into artifacts that actually exist. Symlinks are never
// reported: deleting through a link could reach outside the project.
func collect(project string, eco model.Ecosystem, specs []spec) []*model.Artifact {
	var out []*model.Artifact
	for _, s := range specs {
		p := filepath.Join(project, s.rel)
		fi, err := os.Lstat(p)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 || fi.IsDir() != s.dir {
			continue
		}
		out = append(out, &model.Artifact{
			Path:       p,
			Name:       s.rel,
			Ecosystem:  eco,
			IsDir:      s.dir,
			Confidence: s.confidence,
			Regenerate: s.regenerate,
		})
	}
	return out
}

// SkipDescend lists directory names the walker never enters while looking for
// projects: VCS internals and artifact dirs (which can hold thousands of
// nested package.json / Cargo.toml files that are not the user's projects).
var SkipDescend = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, ".pnpm-store": true, ".yarn": true,
	".next": true, ".nuxt": true, ".svelte-kit": true, ".turbo": true,
	".parcel-cache": true, ".angular": true, ".docusaurus": true,
	".expo": true, ".output": true, ".nx": true, ".vercel": true,
	"coverage": true, ".nyc_output": true, "storybook-static": true,
	"dist": true, "out": true,
	"target": true,
}
