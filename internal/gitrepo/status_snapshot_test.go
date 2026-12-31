// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// legacySnapshot 按改为单次 porcelain v2 之前的多条命令读取状态，作为对照基准。
func legacySnapshot(t *testing.T, dir string) Snapshot {
	t.Helper()
	state := Snapshot{}
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "HEAD").Output(); err == nil {
		state.Head = strings.TrimSpace(string(out))
	}
	state.Unborn = state.Head == ""
	out, err := exec.Command("git", "-C", dir, "symbolic-ref", "--quiet", "--short", "HEAD").Output()
	state.Detached, state.Branch = err != nil, strings.TrimSpace(string(out))
	if state.Detached {
		state.Branch = state.Head[:8]
	}
	state.Files = []File{}
	records := strings.Split(git(t, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all"), "\x00")
	for index := 0; index < len(records); index++ {
		record := records[index]
		if record == "" {
			continue
		}
		file := File{Path: record[3:], Index: record[:1], Working: record[1:2]}
		status := record[:2]
		file.Conflict = strings.Contains(status, "U") || status == "AA" || status == "DD"
		if strings.ContainsAny(status, "RC") {
			index++
			file.OriginalPath = records[index]
		}
		state.Files = append(state.Files, file)
	}
	if !state.Unborn && !state.Detached {
		if out, err := exec.Command("git", "-C", dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}").Output(); err == nil {
			state.Upstream = strings.TrimSpace(string(out))
			fields := strings.Fields(git(t, dir, "rev-list", "--left-right", "--count", "HEAD...@{upstream}"))
			state.Ahead, _ = strconv.Atoi(fields[0])
			state.Behind, _ = strconv.Atoi(fields[1])
		}
	}
	return state
}

func TestSnapshotMatchesLegacyStatusCommands(t *testing.T) {
	repo, dir := fixture(t)
	ctx := context.Background()
	check := func(name string) {
		t.Helper()
		got, err := repo.Snapshot(ctx)
		if err != nil {
			t.Fatal(name, err)
		}
		want := legacySnapshot(t, dir)
		got.Operation, got.Name, got.Path = Operation{}, "", ""
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
	check("unborn")
	write(t, dir, "a file.txt", "one\n")
	write(t, dir, "rename-me.txt", strings.Repeat("rename content\n", 20))
	write(t, dir, "conflict.txt", "base\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "base")
	upstream := t.TempDir()
	git(t, upstream, "init", "--bare")
	git(t, dir, "remote", "add", "origin", upstream)
	git(t, dir, "push", "-u", "origin", "main")
	check("clean with upstream")

	write(t, dir, "a file.txt", "two\n")
	git(t, dir, "mv", "rename-me.txt", "renamed with space.txt")
	write(t, dir, "new dir/untracked 文件.txt", "new\n")
	git(t, dir, "commit", "-m", "ahead", "--", "a file.txt")
	write(t, dir, "a file.txt", "three\n")
	git(t, dir, "add", "a file.txt")
	write(t, dir, "a file.txt", "four\n")
	check("ahead with staged rename, mixed and untracked changes")

	git(t, dir, "push", "origin", "HEAD:refs/heads/other")
	git(t, dir, "branch", "--set-upstream-to=origin/other")
	git(t, dir, "push", "origin", "--delete", "other")
	git(t, dir, "fetch", "--prune", "origin")
	check("upstream gone")

	git(t, dir, "stash", "push", "--include-untracked")
	git(t, dir, "branch", "--set-upstream-to=origin/main")
	git(t, dir, "switch", "-c", "side", "HEAD~1")
	write(t, dir, "conflict.txt", "side\n")
	git(t, dir, "commit", "-am", "side")
	git(t, dir, "switch", "main")
	write(t, dir, "conflict.txt", "main\n")
	git(t, dir, "commit", "-am", "main")
	if err := exec.Command("git", "-C", dir, "merge", "side").Run(); err == nil {
		t.Fatal("expected merge conflict")
	}
	check("conflict")

	git(t, dir, "merge", "--abort")
	git(t, dir, "switch", "--detach", "HEAD~1")
	check("detached")
}

func TestSnapshotBranchIgnoresSameNamedTag(t *testing.T) {
	repo, dir := fixture(t)
	git(t, dir, "commit", "--allow-empty", "-m", "base")
	git(t, dir, "switch", "-c", "a/b/c")
	git(t, dir, "tag", "a/b/c")
	// symbolic-ref --short 会消歧为 heads/a/b/c，推送时被当成分支名而无法匹配当前分支。
	state, err := repo.Snapshot(context.Background())
	if err != nil || state.Branch != "a/b/c" {
		t.Fatalf("branch = %q, %v", state.Branch, err)
	}
}

func TestPathFilesMatchFullStatus(t *testing.T) {
	repo, dir := fixture(t)
	ctx := context.Background()
	for _, name := range []string{"modified.txt", "deleted.txt", "rename-me.txt", "staged.txt", "mode.sh", "dir/nested.txt"} {
		write(t, dir, name, strings.Repeat(name+"\n", 20))
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "base")
	write(t, dir, "modified.txt", "changed\n")
	write(t, dir, "dir/nested.txt", "changed\n")
	if err := os.Remove(filepath.Join(dir, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "mv", "rename-me.txt", "renamed.txt")
	write(t, dir, "staged.txt", "staged\n")
	git(t, dir, "add", "staged.txt")
	write(t, dir, "staged.txt", "staged then edited\n")
	git(t, dir, "update-index", "--chmod=+x", "mode.sh")
	write(t, dir, "intent.txt", strings.Repeat("modified.txt\n", 20))
	git(t, dir, "add", "--intent-to-add", "intent.txt")
	write(t, dir, "new dir/untracked.txt", "new\n")
	full, err := repo.files(ctx)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"rename-me.txt", "dir", "missing.txt"}
	for _, file := range full {
		paths = append(paths, file.Path)
	}
	for _, path := range paths {
		got, err := repo.pathFiles(ctx, []string{path})
		if err != nil {
			t.Fatal(path, err)
		}
		var want, found *File
		for index := range full {
			if full[index].Path == path {
				want = &full[index]
			}
		}
		for index := range got {
			if got[index].Path == path {
				found = &got[index]
			}
		}
		if !reflect.DeepEqual(want, found) {
			t.Fatalf("%s: got %+v, want %+v", path, found, want)
		}
	}
}

func TestReferencesMatchSeparateReads(t *testing.T) {
	repo, dir := fixture(t)
	ctx := context.Background()
	check := func(name string) {
		t.Helper()
		refs, err := repo.References(ctx)
		if err != nil {
			t.Fatal(name, err)
		}
		// 用独立 Git 查询作对照，避免遗漏分支、同名标签或贮藏。
		branchOutput := git(t, dir, "for-each-ref", "--format="+branchFormat, "refs/heads", "refs/remotes")
		records, err := refRecords(branchOutput, branchFieldCount, "无法解析分支")
		if err != nil {
			t.Fatal(name, err)
		}
		branches := parseBranches(records)
		tagOutput := git(t, dir, "for-each-ref", "--format=%(refname:strip=2)%00%(objectname)", "refs/tags")
		records, err = refRecords(tagOutput, 2, "无法解析标签")
		if err != nil {
			t.Fatal(name, err)
		}
		tags := make([]Tag, len(records))
		for i, fields := range records {
			tags[i] = Tag{Name: fields[0], Hash: fields[1]}
		}
		stashes, err := repo.stashes(ctx)
		if err != nil {
			t.Fatal(name, err)
		}
		if want := (References{Branches: branches, Tags: tags, Stashes: stashes}); !reflect.DeepEqual(refs, want) {
			t.Fatalf("%s:\n got %+v\nwant %+v", name, refs, want)
		}
	}
	check("unborn")
	write(t, dir, "a.txt", "one\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "base")
	for _, name := range []string{"a/b", "z", "stash"} {
		git(t, dir, "branch", name)
	}
	git(t, dir, "tag", "a/b")
	git(t, dir, "tag", "-a", "-m", "annotated", "v1")
	git(t, dir, "tag", "stash")
	git(t, dir, "remote", "add", "origin", dir)
	git(t, dir, "fetch", "origin")
	git(t, dir, "remote", "set-head", "origin", "z")
	git(t, dir, "branch", "--set-upstream-to=origin/main")
	check("branches, tags and remotes without stash")
	write(t, dir, "a.txt", "two\n")
	git(t, dir, "stash", "push", "-m", "first")
	write(t, dir, "a.txt", "three\n")
	git(t, dir, "stash", "push", "-m", "second")
	check("with stashes")
	git(t, dir, "stash", "clear")
	check("after clearing stashes")
}

func TestGitDirectoryMatchesRevParse(t *testing.T) {
	repo, dir := fixture(t)
	ctx := context.Background()
	git(t, dir, "commit", "--allow-empty", "-m", "base")
	linkedPath := t.TempDir() + "/linked"
	git(t, dir, "worktree", "add", "-b", "linked", linkedPath)
	linked, err := Open(ctx, linkedPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []*Repository{repo, linked} {
		got, err := target.gitDirectory(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.TrimSuffix(git(t, target.Path, "rev-parse", "--absolute-git-dir"), "\n")
		if !worktreeSamePath(got, want) {
			t.Fatalf("%s: git dir = %q, want %q", target.Path, got, want)
		}
	}
}

func TestGitfileParentComponentDetectsMergeThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires POSIX symlink/.. resolution")
	}
	repo, dir := fixture(t)
	git(t, dir, "commit", "--allow-empty", "-m", "base")
	head := git(t, dir, "rev-parse", "HEAD")
	actual := t.TempDir()
	child := filepath.Join(actual, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	metadata := filepath.Join(actual, "metadata")
	if err := os.Rename(filepath.Join(dir, ".git"), metadata); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "metadata"), 0700); err != nil {
		t.Fatal(err)
	}
	testSymlink(t, child, filepath.Join(dir, "hop"))
	write(t, dir, ".git", "gitdir: hop/../metadata\n")
	write(t, metadata, "MERGE_HEAD", head+"\n")
	if resolved := git(t, dir, "rev-parse", "--absolute-git-dir"); !worktreeSamePath(resolved, metadata) {
		t.Fatalf("Git resolved gitfile to %q, want %q", resolved, metadata)
	}
	operation, err := repo.operation(context.Background())
	if err != nil || operation.Kind != "merge" || operation.Token == "" {
		t.Fatalf("merge not detected: %+v, %v", operation, err)
	}
	if directory, ok := localGitDirectory(dir); ok {
		t.Fatalf("gitfile with parent path component accepted by fast path: %q", directory)
	}
}

func TestOpenRootWithNewline(t *testing.T) {
	name := portableTestPath("line\nbreak", "中文 line break")
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init")
	repo, err := Open(context.Background(), filepath.Join(dir, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if !worktreeSamePath(repo.Path, dir) || filepath.Base(repo.Path) != name {
		t.Fatalf("root = %q", repo.Path)
	}
	if _, err := Open(context.Background(), filepath.Join(dir, ".git")); err == nil {
		t.Fatal("Git 目录内部不应视为工作区")
	}
}

func TestRemoteConfigsMatchSingleRemoteTokens(t *testing.T) {
	repo, dir := fixture(t)
	ctx := context.Background()
	if configs, err := repo.RemoteConfigs(ctx); err != nil || len(configs) != 0 {
		t.Fatalf("empty remotes: %+v %v", configs, err)
	}
	git(t, dir, "config", "remote.pushDefault", "origin")
	git(t, dir, "remote", "add", "origin", "https://example.test/a.git")
	git(t, dir, "config", "--add", "remote.origin.url", "https://example.test/b.git")
	git(t, dir, "config", "remote.origin.pushurl", "short:push")
	git(t, dir, "config", "url.ssh://push.example.test/.pushInsteadOf", "short:")
	git(t, dir, "remote", "add", "a", "/tmp/a")
	git(t, dir, "remote", "add", "a.b", "/tmp/a.b")
	git(t, dir, "config", "remote.Upper.url", "/tmp/upper")
	git(t, dir, "config", "remote.fetchonly.fetch", "+refs/heads/*:refs/remotes/fetchonly/*")
	configs, err := repo.RemoteConfigs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, config := range configs {
		names = append(names, config.Name)
		single, err := repo.remoteConfig(ctx, config.Name)
		if err != nil {
			t.Fatal(config.Name, err)
		}
		if !reflect.DeepEqual(config, single) {
			t.Fatalf("%s:\nlist   %+v\nsingle %+v", config.Name, config, single)
		}
	}
	if want := strings.Fields(git(t, dir, "remote")); !reflect.DeepEqual(names, want) {
		t.Fatalf("remote names = %v, want %v", names, want)
	}
}
