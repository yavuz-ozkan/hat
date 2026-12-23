package memory

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyMatchesClaudeFolderNames(t *testing.T) {
	cases := map[string]string{
		`C:\Windows\System32`:         "C--Windows-System32",
		`C:\dev\git\myapp`:            "C--dev-git-myapp",
		"/home/someone/src/my.repo":   "-home-someone-src-my-repo",
		`c:\Users\someone\jolie`:      "c--Users-someone-jolie",
		"/home/someone/caf\u00e9":     "-home-someone-caf-",
		"/home/someone/\U0001F680app": "-home-someone---app",
	}
	for root, want := range cases {
		if got := Key(root); got != want {
			t.Errorf("Key(%q) = %q, want %q", root, got, want)
		}
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func sameFolder(a, b string) bool {
	ca, _ := filepath.EvalSymlinks(a)
	cb, _ := filepath.EvalSymlinks(b)
	return strings.EqualFold(filepath.Clean(ca), filepath.Clean(cb))
}

func TestProjectRootOutsideGitIsTheFolder(t *testing.T) {
	dir := t.TempDir()
	if got := ProjectRoot(dir); !sameFolder(got, dir) {
		t.Errorf("ProjectRoot = %q, want %q", got, dir)
	}
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func repoWithACommit(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "start")
}

func TestProjectRootMapsSubfoldersAndWorktreesToTheRepo(t *testing.T) {
	needGit(t)
	base := longPathTempDir(t)
	repo := filepath.Join(base, "repo")
	repoWithACommit(t, repo)
	worktree := filepath.Join(base, "repo-feature")
	runGit(t, repo, "worktree", "add", "-q", worktree)

	for _, dir := range []string{repo, filepath.Join(repo, "sub"), worktree} {
		if got := ProjectRoot(dir); !sameFolder(got, repo) {
			t.Errorf("ProjectRoot(%q) = %q, want the repo %q", dir, got, repo)
		}
	}
}

func TestProjectRootOfABareReposWorktreeIsTheBareRepo(t *testing.T) {
	needGit(t)
	base := longPathTempDir(t)
	repoWithACommit(t, filepath.Join(base, "source"))
	bare := filepath.Join(base, "project")
	runGit(t, base, "clone", "-q", "--bare", filepath.Join(base, "source"), bare)
	worktree := filepath.Join(base, "project-main")
	runGit(t, bare, "worktree", "add", "-q", worktree)

	if got := ProjectRoot(worktree); !sameFolder(got, bare) {
		t.Errorf("ProjectRoot(%q) = %q, want the bare repo %q", worktree, got, bare)
	}
}

func TestProjectRootOfASubmoduleIsTheSubmodule(t *testing.T) {
	needGit(t)
	base := longPathTempDir(t)
	repoWithACommit(t, filepath.Join(base, "lib"))
	super := filepath.Join(base, "super")
	repoWithACommit(t, super)
	runGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", filepath.Join(base, "lib"), "lib")
	submodule := filepath.Join(super, "lib")

	if got := ProjectRoot(submodule); !sameFolder(got, submodule) {
		t.Errorf("ProjectRoot(%q) = %q, want the submodule itself", submodule, got)
	}
}

func TestStoreForIsTheProjectsMemoryFolderUnderTheHost(t *testing.T) {
	dir := t.TempDir()
	host := Host{ProjectsDir: filepath.Join("home", ".claude", "projects")}

	got, ok := host.StoreFor(dir).Dir()

	if want := filepath.Join(host.ProjectsDir, Key(ProjectRoot(dir)), "memory"); !ok || got != want {
		t.Errorf("Dir = %q, %t, want %q", got, ok, want)
	}
}

func TestStoreHasNoFolderWhereClaudeWouldHashTheName(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("a", maxKeyLength+20))
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Skip("filesystem refused a long folder name")
	}

	if dir, ok := (Host{ProjectsDir: "projects"}).StoreFor(long).Dir(); ok {
		t.Errorf("Dir = %q, want none past %d characters", dir, maxKeyLength)
	}
}
