package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A worktree shares its main checkout's packages only while its dependency
// files say the same about packages; what else they say doesn't count.
func TestChangedDependencyFile(t *testing.T) {
	t.Parallel()
	pyproject := func(deps, tool string) string {
		return "[project]\nname = \"app\"\nversion = \"1.0\"\ndependencies = [\n  " + deps + "\n]\n\n[tool.ruff]\n" + tool + "\n"
	}
	lock := func(version, flask string) string {
		return `{"name":"app","version":"` + version + `","lockfileVersion":3,"packages":{"":{"name":"app","version":"` + version +
			`"},"node_modules/flask":{"version":"` + flask + `"}}}`
	}
	cases := []struct {
		name       string
		kind       string
		main, tree map[string]string
		want       string
	}{
		{"the same requirements", "python",
			map[string]string{"requirements.txt": "flask==3.0\n"}, map[string]string{"requirements.txt": "flask==3.0\n"}, ""},
		{"another version", "python",
			map[string]string{"requirements.txt": "flask==3.0\n"}, map[string]string{"requirements.txt": "flask==3.1\n"}, "requirements.txt"},
		{"a new package", "python",
			map[string]string{"requirements.txt": "flask\n"}, map[string]string{"requirements.txt": "flask\nrequests\n"}, "requirements.txt"},
		{"a new comment", "python",
			map[string]string{"requirements.txt": "flask\n"}, map[string]string{"requirements.txt": "# web\nflask  # the app\n\n"}, ""},
		{"another requirements file", "python",
			map[string]string{"requirements.txt": "flask\n"}, map[string]string{"requirements.txt": "flask\n", "requirements-dev.txt": "pytest\n"},
			"requirements-dev.txt"},
		{"pyproject's tool settings", "python",
			map[string]string{"pyproject.toml": pyproject(`"flask>=3",`, "line-length = 88")},
			map[string]string{"pyproject.toml": pyproject(`"flask>=3",`, "line-length = 120")}, ""},
		{"pyproject's packages", "python",
			map[string]string{"pyproject.toml": pyproject(`"flask>=3",`, "line-length = 88")},
			map[string]string{"pyproject.toml": pyproject("\"flask>=3\",\n  \"requests\",", "line-length = 88")}, "pyproject.toml"},
		{"a uv lockfile", "python",
			map[string]string{"uv.lock": "a"}, map[string]string{"uv.lock": "b"}, "uv.lock"},
		{"package.json's scripts", "node",
			map[string]string{"package.json": `{"scripts":{"dev":"vite"},"dependencies":{"react":"^18"}}`},
			map[string]string{"package.json": `{"scripts":{"dev":"vite --open"},"dependencies":{"react":"^18"}}`}, ""},
		{"package.json's packages", "node",
			map[string]string{"package.json": `{"dependencies":{"react":"^18"}}`},
			map[string]string{"package.json": `{"dependencies":{"react":"^19"}}`}, "package.json"},
		{"a dev package", "node",
			map[string]string{"package.json": `{"dependencies":{"react":"^18"}}`},
			map[string]string{"package.json": `{"dependencies":{"react":"^18"},"devDependencies":{"vite":"^5"}}`}, "package.json"},
		{"the project's own version in its lockfile", "node",
			map[string]string{"package.json": `{"version":"1.0.0"}`, "package-lock.json": lock("1.0.0", "1.0")},
			map[string]string{"package.json": `{"version":"1.1.0"}`, "package-lock.json": lock("1.1.0", "1.0")}, ""},
		{"a locked version", "node",
			map[string]string{"package-lock.json": lock("1.0.0", "1.0")},
			map[string]string{"package-lock.json": lock("1.0.0", "1.1")}, "package-lock.json"},
		{"a new lockfile", "node",
			map[string]string{"package.json": `{}`}, map[string]string{"package.json": `{}`, "pnpm-lock.yaml": "lockfileVersion: 9\n"},
			"pnpm-lock.yaml"},
	}
	for _, c := range cases {
		main, tree := writePythonProject(t, c.main), writePythonProject(t, c.tree)
		if got := changedDependencyFile(tree, main, c.kind); got != c.want {
			t.Errorf("%s: changedDependencyFile = %q, want %q", c.name, got, c.want)
		}
	}
}

// A branch that changes its packages doesn't run on the main checkout's:
// its preview offers to install its own before starting it, and says why.
func TestBranchWithOtherPackagesGetsItsOwn(t *testing.T) {
	t.Parallel()
	t.Run("python", func(t *testing.T) {
		t.Parallel()
		main, worktree := repoWithWorktree(t)
		if msg := pythonBranchPackagesMessage(worktree); msg != "" {
			t.Fatalf("with the main checkout's packages, it says %q", msg)
		}
		if err := os.WriteFile(filepath.Join(worktree, "requirements.txt"), []byte("flask\nrequests\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := sharedPythonEnv(worktree); got != "" {
			t.Fatalf("with other packages, it runs on the main checkout's, %q", got)
		}
		msg := pythonBranchPackagesMessage(worktree)
		realMain, _ := filepath.EvalSymlinks(main)
		for _, want := range []string{"changes its packages (its requirements.txt isn't the main checkout's)",
			filepath.Join(realMain, ".venv"), "Install its packages from requirements.txt"} {
			if !strings.Contains(msg, want) {
				t.Errorf("it says %q, without %q", msg, want)
			}
		}
		if got, want := mainPythonEnv(worktree), venvPythonPath(realMain); got != want {
			t.Errorf("its own .venv would be made from %q, want the main checkout's Python, %q", got, want)
		}
	})
	t.Run("node", func(t *testing.T) {
		t.Parallel()
		_, inside, _ := nodeRepoWithWorktrees(t)
		if err := os.WriteFile(filepath.Join(inside, "package.json"),
			[]byte(`{"name":"app","scripts":{"dev":"node server.js"},"dependencies":{"express":"^5"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := sharedNodeModules(inside); got != "" {
			t.Fatalf("with other packages, it runs on the main checkout's, %q", got)
		}
		plan := detectPreviewModeAtRoot("default", "review-queue", inside)
		if !plan.NeedsInstall || plan.CanDevPreview {
			t.Fatalf("its preview plan = %+v, want it to need an install", plan)
		}
		if msg := nodeMissingMessage(inside, ""); !strings.Contains(msg, "changes its packages (its package.json isn't the main checkout's)") ||
			!strings.Contains(msg, "npm install") {
			t.Errorf("it says %q", msg)
		}
	})
}
