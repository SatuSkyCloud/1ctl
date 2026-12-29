package docker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeIgnorePattern(t *testing.T) {
	tests := map[string]string{
		"/node_modules":   "node_modules",
		"/.git":           ".git",
		"./dist":          "dist",
		"dist/":           "dist",
		"/build/":         "build",
		"**/node_modules": "**/node_modules",
		"!/keep.txt":      "!keep.txt",
		"! important.md":  "!important.md",
		"*.log":           "*.log",
		"a//b":            "a/b",
		"/":               "/",
		"!":               "",
	}
	for in, want := range tests {
		if got := normalizeIgnorePattern(in); got != want {
			t.Errorf("normalizeIgnorePattern(%q) = %q, want %q", in, got, want)
		}
	}
}

// Issue #132: the .dockerignore written by fly launch's Node generator uses
// root-anchored patterns. They matched nothing, so node_modules and .git were
// uploaded and the build upload was refused with HTTP 413.
//
// The test goes through readDockerignore and shouldIgnore, the two pieces the
// packer uses for every path, so it does not depend on PackageContext's signature.
func TestRootAnchoredPatternsExcludePaths(t *testing.T) {
	patterns := patternsFrom(t, "/.git\n/node_modules\n.dockerignore\n.env\nDockerfile\nfly.toml\n")

	for _, path := range []string{"node_modules", "node_modules/next/package.json", ".git", ".git/HEAD", ".env", "fly.toml"} {
		if !shouldIgnore(path, patterns) {
			t.Errorf("shouldIgnore(%q) = false, want true with patterns %v", path, patterns)
		}
	}
	for _, path := range []string{"package.json", "app/page.tsx", "src/node_modules_helper.ts"} {
		if shouldIgnore(path, patterns) {
			t.Errorf("shouldIgnore(%q) = true, want false with patterns %v", path, patterns)
		}
	}
}

// A root-anchored re-include must still re-include.
func TestRootAnchoredNegation(t *testing.T) {
	patterns := patternsFrom(t, "*.md\n!/README.md\n")
	if shouldIgnore("README.md", patterns) {
		t.Error("README.md is ignored, want it re-included by !/README.md")
	}
	if !shouldIgnore("NOTES.md", patterns) {
		t.Error("NOTES.md is kept, want it ignored by *.md")
	}
}

// A pattern starts at the root of the context, as in Docker. "docs/" used to
// remove src/pages/docs too, and the build failed on a missing file.
func TestIgnorePatternDepth(t *testing.T) {
	tests := []struct {
		name, dockerignore string
		ignored, kept      []string
	}{
		{"folder", "docs/\n", []string{"docs", "docs/a.txt", "docs/b/c.txt"}, []string{"src/docs", "src/pages/docs/Home.tsx", "docs.go"}},
		{"file name", "Makefile\n", []string{"Makefile"}, []string{"tools/Makefile"}},
		{"extension", "*.md\n", []string{"README.md"}, []string{"src/content/index.md"}},
		{"any depth", "**/docs\n**/*.md\n", []string{"docs/a", "src/docs/a.txt", "src/a.md", "a.md"}, []string{"src/a.txt"}},
		{"wildcard folder", "*/cache\n", []string{"a/cache", "a/cache/b/c"}, []string{"cache", "a/b/cache"}},
		{"path", "a/b\n", []string{"a/b", "a/b/c"}, []string{"a/bc", "x/a/b"}},
		{"everything but one folder", "*\n!src\n", []string{"README.md", "docs/a"}, []string{"src", "src/a.go", "src/b/c.go"}},
		{"last match wins", "src\n!src/a\nsrc/a/b\n", []string{"src/x", "src/a/b", "src/a/b/c"}, []string{"src/a", "src/a/c"}},
		{"names kept out at any depth", "node_modules\n.env\n.env.*\n!.env.example\n*.pem\n.npmrc\n",
			[]string{"node_modules/a", "apps/web/node_modules/a", ".env", "apps/web/.env", "apps/web/.env.local", "certs/a.pem", "web/.npmrc"},
			[]string{".env.example", "apps/web/.env.example", "src/env.ts"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patterns := patternsFrom(t, tt.dockerignore)
			for _, path := range tt.ignored {
				if !shouldIgnore(path, patterns) {
					t.Errorf("%q is sent, want it left out", path)
				}
			}
			for _, path := range tt.kept {
				if shouldIgnore(path, patterns) {
					t.Errorf("%q is left out, want it sent", path)
				}
			}
		})
	}
}

func patternsFrom(t *testing.T, dockerignore string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".dockerignore"), []byte(dockerignore), 0o600); err != nil {
		t.Fatal(err)
	}
	patterns, err := readDockerignore(dir)
	if err != nil {
		t.Fatalf("readDockerignore() error = %v", err)
	}
	return patterns
}
