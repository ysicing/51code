// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
)

func TestNativeRemoteLibrarySearchAndRemove(t *testing.T) {
	app, _, finish := nativeFixture(t)
	app.showLibrary()
	for _, repo := range []gitrepo.SSHWorkspace{{Host: "staging", Path: "/opt/web"}, {Host: "devbox", Path: "/srv/api"}} {
		var err error
		app.library, err = app.service.manager.RememberSSH(t.Context(), repo, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	tester := ui.NewTester(app.view, 1024, 680)
	if err := tester.Click(locales.RemoteRepositories()); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "remote-repositories.png")
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, dir, "remote-repositories-dark.png")
	}
	if err := tester.Click(locales.SearchSshRepositories()); err != nil {
		t.Fatal(err)
	}
	tester.Type("STAGING")
	if !tester.HasText("web") || tester.HasText("api") {
		t.Fatal("主机搜索没有筛选仓库")
	}
	app.remoteQuery = "/srv/"
	tester.Frame()
	if !tester.HasText("api") || tester.HasText("web") {
		t.Fatal("路径搜索没有筛选仓库")
	}
	if err := tester.Click(locales.Manage() + " devbox:/srv/api"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem(locales.RemoveFromListMenu()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.Remove()); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if len(app.library.SSHRepositories) != 1 || !tester.HasText(locales.NoMatchingRepositories()) {
		t.Fatal("移除后列表未更新")
	}
	if err := tester.Click(locales.LocalRepositories()); err != nil {
		t.Fatal(err)
	}
	if app.remoteLibrary || !nativeLibrarySearchVisible(tester) {
		t.Fatal("切回本地仓库后未恢复本地列表")
	}
}

func TestNativeSharedRepositoryGroups(t *testing.T) {
	app, _, finish := nativeFixture(t)
	localPath := app.repository.snapshot.Path
	app.showLibrary()
	library, err := app.service.CreateGroup("团队")
	if err != nil {
		t.Fatal(err)
	}
	group := library.Groups[0]
	repo := gitrepo.SSHWorkspace{Host: "staging", Path: "/srv/remote-api"}
	app.library, err = app.service.manager.RememberSSH(t.Context(), repo, "")
	if err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(app.view, 1024, 680)
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	visible := func(local, remote bool) {
		t.Helper()
		if tester.HasText(localPath) != local || tester.HasText("staging:/srv/remote-api") != remote {
			t.Fatalf("列表内容不符，预期本地 %v，远程 %v", local, remote)
		}
	}
	visible(true, false)
	click(locales.Ungrouped())
	visible(true, true)
	if !tester.HasText("2") {
		t.Fatal("未分组未合计本地和远程仓库")
	}
	localName := filepath.Base(localPath)
	checkOrder := func(remoteFirst bool) {
		t.Helper()
		localRow, localFound := tester.AccessByRole(ui.RoleButton, localName)
		remoteRow, remoteFound := tester.AccessByRole(ui.RoleButton, "remote-api")
		if !localFound || !remoteFound || (remoteRow.Bounds.Y < localRow.Bounds.Y) != remoteFirst {
			t.Fatal("排序未覆盖组内的两类仓库")
		}
	}
	checkOrder(false)
	app.prefs.LibraryOrder = "recent"
	tester.Frame()
	checkOrder(true)
	app.query = "staging"
	tester.Frame()
	visible(false, true)
	app.query = ""
	tester.Frame()
	click(locales.Manage() + " staging:/srv/remote-api")
	if err := tester.ChooseMenuItem(locales.MoveToGroup(), group.Name); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	visible(true, false)
	click(group.Name)
	visible(false, true)
	click(locales.ConnectSshRepository())
	if app.group != group.ID || app.addRepositoryGroup() != group.ID || app.dialog == nil {
		t.Fatal("分组中连接 SSH 未保留当前入口")
	}
	app.closeDialog(app.dialog)
	tester.Frame()
	click(locales.RemoteRepositories())
	visible(false, true)
	click(locales.LocalRepositories())
	visible(true, false)
}

func TestNativeSSHWorkspaceWindow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	shim := "#!/bin/sh\nexport HOME=\"$SSH_TEST_REMOTE_HOME\"\nexec sh -s\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(shim), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	checkSSHWorkspaceWindow(t, "devbox")
}

func TestNativeSSHFileChangesBadge(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.repository, app.writable, app.screen = nil, false, "sshChanges"
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: "/workspace/sample-repo"}
	app.ssh = &nativeSSHWorkspace{repo: repo}
	snapshot := gitrepo.Snapshot{Path: repo.Path, Branch: "main", Files: make([]gitrepo.File, 148)}
	for index := range snapshot.Files {
		snapshot.Files[index] = gitrepo.File{Path: fmt.Sprintf("file-%03d.txt", index), Index: " ", Working: "M"}
	}
	// 同一文件同时有已暂存和未暂存的改动时，侧栏只计一次。
	snapshot.Files[0].Index = "M"
	app.ssh.update(snapshot, nil)
	tester := ui.NewTester(app.sidebar, 240, 480)
	for _, dark := range []bool{false, true} {
		tester.SetDark(dark)
		row, found := tester.AccessByRole(ui.RoleTreeItem, locales.FileChanges())
		badge, visible := tester.Find("148")
		if !found || row.Offscreen || !visible || badge.Y < row.Bounds.Y || badge.Y+badge.H > row.Bounds.Y+row.Bounds.H {
			t.Fatal("文件变更行应显示 148 个变更文件")
		}
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, ui.NewTester(app.view, 1024, 660), dir, "ssh-file-changes-count.png")
	}
	snapshot.Files = nil
	app.ssh.update(snapshot, nil)
	tester.Frame()
	_, oldCount := tester.Find("148")
	_, zeroCount := tester.Find("0")
	if oldCount || zeroCount {
		t.Fatal("工作区没有变更后应隐藏计数")
	}
}

func TestNativeSSHReferenceTree(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.repository, app.writable, app.screen = nil, false, "sshChanges"
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: "/workspace/sample-repo"}
	app.ssh = &nativeSSHWorkspace{repo: repo}
	snapshot := gitrepo.Snapshot{Path: repo.Path, Branch: "main", SSHRemotes: []string{"empty", "origin", "team/mirror"}}
	refs := []string{
		"refs/heads/main",
		"refs/heads/feature/work",
		"refs/tags/release/v1.0.0",
		"refs/remotes/origin/main",
		"refs/remotes/origin/dependabot/go_modules/internal/long-module-name",
		"refs/remotes/team/mirror/release/next",
	}
	app.ssh.update(snapshot, refs)
	tester := ui.NewTester(app.view, 1024, 790)
	local, tags := locales.LocalBranches(), locales.Tags()
	origin := locales.Remote() + " origin"
	mirror := locales.Remote() + " team/mirror"
	assertGroup := func(label, leaf string, expanded bool) {
		t.Helper()
		header, found := tester.AccessByRole(ui.RoleTreeItem, label)
		if !found {
			t.Fatalf("缺少引用分组 %s", label)
		}
		if _, found := tester.Find(leaf); found != expanded {
			t.Fatalf("%s 的可见状态应为 %t", leaf, expanded)
		}
		if !header.Expandable || header.Expanded != expanded {
			t.Fatalf("%s 应可折叠，且向辅助技术报告展开状态为 %t", label, expanded)
		}
	}
	toggle := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
	}
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
			header, _ := tester.AccessByRole(ui.RoleTreeItem, origin)
			tester.Move(header.Bounds.X+header.Bounds.W/2, header.Bounds.Y+header.Bounds.H/2)
			tester.Advance(200 * time.Millisecond)
			saveNativeScreenshot(t, tester, dir, name)
		}
	}
	assertGroup(local, "feature/work", true)
	assertGroup(tags, "release/v1.0.0", false)
	assertGroup(origin, "origin/main", false)
	assertGroup(mirror, "team/mirror/release/next", false)
	if _, found := tester.Find(locales.Remote() + " empty"); !found {
		t.Fatal("还没有跟踪分支的远端也应显示")
	}
	capture("ssh-references-default-light.png")

	toggle(local)
	toggle(tags)
	toggle(origin)
	assertGroup(local, "feature/work", false)
	assertGroup(tags, "release/v1.0.0", true)
	assertGroup(origin, "origin/main", true)
	assertGroup(mirror, "team/mirror/release/next", false)
	app.ssh.update(snapshot, append(refs, "refs/remotes/origin/next"))
	tester.Frame()
	assertGroup(local, "feature/work", false)
	assertGroup(tags, "release/v1.0.0", true)
	assertGroup(origin, "origin/main", true)
	if _, found := tester.Find("origin/next"); !found {
		t.Fatal("远程分组展开后应显示刷新出的分支")
	}
	tester.Key(0, ui.KeyLeft)
	assertGroup(origin, "origin/main", false)
	tester.Key(0, ui.KeyRight)
	assertGroup(origin, "origin/main", true)
	tester.SetSize(780, 540)
	tester.SetDark(true)
	sidebar, found := tester.AccessByRole(ui.RoleTree, locales.RepositoryNavigation())
	if !found {
		t.Fatal("紧凑窗口缺少仓库侧栏")
	}
	tester.Scroll(sidebar.Bounds.X+sidebar.Bounds.W/2, sidebar.Bounds.Y+sidebar.Bounds.H/2, 0, 360)
	assertGroup(origin, "origin/main", true)
	if header, _ := tester.AccessByRole(ui.RoleTreeItem, origin); header.Offscreen {
		t.Fatal("紧凑窗口滚动后看不到 origin")
	}
	capture("ssh-references-expanded-dark.png")
}

func TestNativeSSHWriteControls(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本地 SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nexec sh -s\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	desktop, dir, updates, _ := desktopFixture(t)
	window := desktop.newApp()
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: dir}
	nativeGit(t, dir, "branch", "topic")
	nativeGit(t, dir, "tag", "release/preview")
	nativeGit(t, dir, "remote", "add", "team/mirror", dir)
	nativeGit(t, dir, "update-ref", "refs/remotes/team/mirror/topic", "HEAD")
	writeNativeFile(t, dir, "hello.txt", "ssh changes\n")
	snapshot, refs, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	window.ssh = &nativeSSHWorkspace{repo: repo}
	window.ssh.update(snapshot, refs)
	window.screen = "sshChanges"
	desktop.showWindow(window)
	tester := ui.NewTester(window.view, 1024, 680)
	click := func(label string) {
		t.Helper()
		tester.Frame()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	finish := func() {
		t.Helper()
		runBackgroundUpdates(t, updates, func() bool { return !window.busy && window.readTask == nil })
		if window.problem != "" {
			t.Fatal(window.problem)
		}
		tester.Frame()
	}
	click(locales.StageAll())
	finish()
	if !isStaged(window.ssh.snapshot.Files[0]) {
		t.Fatal("暂存后没有刷新远端状态")
	}
	click(locales.UnstageAll())
	finish()
	click(locales.SelectUnstagedFile("hello.txt"))
	click(locales.StageSelected())
	finish()
	click(locales.CommitMessage())
	tester.Type("commit from SSH window")
	if !window.prepareClose() {
		t.Fatal("SSH 草稿无法保存")
	}
	reopened := newNativeApp(window.service, window.stateFile)
	t.Cleanup(reopened.cancel)
	reopened.ssh, reopened.screen = window.ssh, "sshChanges"
	field, found := ui.NewTester(reopened.view, 1024, 680).AccessByRole(ui.RoleTextField, locales.CommitMessage())
	if !found || field.Value != "commit from SSH window" {
		t.Fatalf("重新打开窗口后未恢复草稿: %q", field.Value)
	}
	click(locales.CommitFiles(1))
	finish()
	if window.prefs.Drafts[sshRepositoryKey(repo)] != "" || nativeGit(t, dir, "log", "-1", "--format=%s") != "commit from SSH window" {
		t.Fatal("远端提交未成功或未清除草稿")
	}
	tester.SetSize(1024, 820)
	click(locales.Tags())
	click("release/preview")
	finish()
	if window.ssh.ref != "refs/tags/release/preview" {
		t.Fatal("标签没有打开对应的历史")
	}
	click(locales.CommitHistory())
	finish()
	if window.ssh.ref != "" || window.refSelected != (nativeRefKey{}) {
		t.Fatal("从引用历史返回时应恢复全部提交并清除引用选中状态")
	}
	click(locales.Remote() + " team/mirror")
	click("team/mirror/topic")
	finish()
	if window.ssh.ref != "refs/remotes/team/mirror/topic" || window.ssh.snapshot.Branch != "main" {
		t.Fatal("远程分支应只筛选历史")
	}
	click("topic")
	finish()
	if window.ssh.ref != "refs/heads/topic" || window.dialog != nil || window.ssh.snapshot.Branch != "main" {
		t.Fatal("单击本地分支应只筛选历史")
	}
	if err := tester.RightClick("topic"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem(locales.Checkout()); err != nil {
		t.Fatal(err)
	}
	click(locales.Cancel())
	if nativeGit(t, dir, "branch", "--show-current") == "topic" {
		t.Fatal("取消后不应切换分支")
	}
	tester.Advance(time.Second)
	click("topic")
	click("topic")
	click(locales.Checkout())
	finish()
	if window.ssh.snapshot.Branch != "topic" {
		t.Fatal("切换分支后未刷新")
	}
	window.ssh.snapshot.SSHWritable = false
	tester.Frame()
	if !tester.HasText(locales.SshReadOnlyWorkspace()) {
		t.Fatal("缺少写权限时应标识只读")
	}
	window.sshSyncDialog(true)
	if window.dialog != nil {
		t.Fatal("只读仓库不能推送")
	}
}

func TestNativeSSHSyncCancelRefreshesRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("本地 SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	shim := `#!/bin/sh
script=$(cat)
case "$script" in
  *' push --no-follow-tags '*) printf started > "$SSH_TEST_SYNC_STARTED"; exec sleep 30 ;;
esac
printf '%s\n' "$script" | sh -s
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(shim), 0700); err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(bin, "started")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SSH_TEST_SYNC_STARTED", started)
	desktop, dir, updates, _ := desktopFixture(t)
	window := desktop.newApp()
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: dir}
	snapshot, refs, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	window.ssh = &nativeSSHWorkspace{repo: repo}
	window.ssh.update(snapshot, refs)
	window.screen = "sshChanges"
	desktop.showWindow(window)
	window.sshSyncDialog(true)
	syncDialog := window.dialog
	syncDialog.submit(syncDialog)
	tester := ui.NewTester(window.view, 1024, 680)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("SSH 传输没有开始")
		}
		time.Sleep(10 * time.Millisecond)
	}
	writeNativeFile(t, dir, "after-sync-start.txt", "new remote state\n")
	if err := tester.Click(locales.CancelOperation()); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return !window.busy && window.readTask == nil })
	if window.operationCancel != nil || window.dialog == syncDialog || !window.ssh.snapshot.SSHWritable ||
		!fileExists(window.ssh.snapshot.Files, "after-sync-start.txt", false) || window.problem != locales.SshSyncCanceled() {
		t.Fatalf("取消后未独立刷新或没有反馈: %q %+v", window.problem, window.ssh.snapshot)
	}
}

func nativeSSHTestWorkspace(t *testing.T) (*nativeApp, string, <-chan func()) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("本地 SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nexec sh -s\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	desktop, dir, updates, _ := desktopFixture(t)
	app := desktop.newApp()
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: dir}
	snapshot, refs, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	app.ssh, app.screen = &nativeSSHWorkspace{repo: repo}, "sshChanges"
	app.ssh.update(snapshot, refs)
	desktop.showWindow(app)
	return app, dir, updates
}

func TestNativeSSHHistoryPagingKeepsRevisionSnapshot(t *testing.T) {
	app, path, updates := nativeSSHTestWorkspace(t)
	writeNativePagedHistory(t, path, 110)
	want := strings.Fields(nativeGit(t, path, "rev-list", "--topo-order", "HEAD"))
	app.startSSHHistory("refs/heads/main", "")
	drain := func() {
		t.Helper()
		runBackgroundUpdates(t, updates, func() bool { return !app.busy && app.readTask == nil })
		if app.problem != "" {
			t.Fatal(app.problem)
		}
	}
	drain()
	if len(app.history) != gitrepo.DefaultHistoryPageSize || !app.historyMore {
		t.Fatal("首屏未建立远端分页")
	}
	nativeGit(t, path, "update-ref", "refs/heads/main", "HEAD~1")
	app.readSSHHistoryPage(true)
	drain()
	assertNativeHistoryHashes(t, app, want)
}

func TestNativeSSHHistoryRetryRefreshesPrunedSnapshot(t *testing.T) {
	app, path, updates := nativeSSHTestWorkspace(t)
	writeNativePagedHistory(t, path, 110)
	app.startSSHHistory("refs/heads/main", "")
	drain := func() {
		t.Helper()
		runBackgroundUpdates(t, updates, func() bool { return !app.busy && app.readTask == nil })
	}
	drain()
	if app.problem != "" || len(app.history) != 100 {
		t.Fatalf("未读取远端首屏：%q", app.problem)
	}
	first := app.history[0].Hash
	want := pruneNativeHistoryTip(t, path)
	app.searchHistory(true)
	drain()
	if !app.historyPagePaused || app.problem == "" || len(app.history) != 100 || app.history[0].Hash != first {
		t.Fatal("原起点不可用时应保留已读远端历史")
	}
	dismissNativeError(t, app)

	app.searchHistory(true)
	drain()
	if app.problem != "" || len(app.history) != 100 || app.history[0].Hash != want[0] {
		t.Fatalf("重试未刷新远端历史起点：%q", app.problem)
	}
	app.searchHistory(true)
	drain()
	assertNativeHistoryHashes(t, app, want)
}

func TestNativeSSHHistoryReloadsAfterWriteAndRefresh(t *testing.T) {
	app, dir, updates := nativeSSHTestWorkspace(t)
	drain := func() {
		t.Helper()
		runBackgroundUpdates(t, updates, func() bool { return !app.busy && app.readTask == nil })
		if app.problem != "" {
			t.Fatal(app.problem)
		}
	}
	nativeGit(t, dir, "commit", "--allow-empty", "-m", "SSH history cache initial")
	app.refreshSSH()
	drain()
	app.switchSSH("screen:sshHistory")
	drain()
	app.switchSSH("screen:search")
	app.historyQuery = "SSH history cache"
	app.searchHistory(false)
	drain()
	if !app.historyLoaded || len(app.history) != 1 {
		t.Fatalf("提交搜索没有建立初始缓存: %+v", app.history)
	}
	app.switchSSH("screen:sshChanges")
	drain()

	assertReload := func(wantMatches int) {
		t.Helper()
		if app.browseState.historyLoaded || app.searchState.historyLoaded || !app.insights.checked.IsZero() || app.pathSearch.quickPaths != nil {
			t.Fatal("远端状态更新后仍保留旧缓存")
		}
		app.switchSSH("screen:sshHistory")
		if app.readTask == nil || app.readTask.kind != nativeReadHistory {
			t.Fatal("切回提交历史应重新读取")
		}
		drain()
		if !app.historyLoaded || len(app.history) == 0 || app.history[0].Hash != app.ssh.snapshot.Head {
			t.Fatalf("提交历史未更新到新 HEAD: %+v", app.history)
		}
		app.switchSSH("screen:search")
		if app.readTask == nil || app.readTask.kind != nativeReadHistory || len(app.history) != 0 {
			t.Fatal("切回提交搜索应重新读取并清除旧结果")
		}
		drain()
		if !app.historyLoaded || len(app.history) != wantMatches || app.history[0].Hash != app.ssh.snapshot.Head {
			t.Fatalf("提交搜索未更新到新 HEAD: %+v", app.history)
		}
		app.switchSSH("screen:sshChanges")
		drain()
	}

	writeNativeFile(t, dir, "hello.txt", "remote commit\n")
	nativeGit(t, dir, "add", "hello.txt")
	repo, expected := app.ssh.repo, app.ssh.snapshot
	prepared, err := repo.PrepareCommit(t.Context(), expected, false)
	if err != nil {
		t.Fatal(err)
	}
	app.insights = &nativeInsights{checked: time.Now()}
	app.pathSearch.quickPaths = []nativeQuickPath{{}}
	app.runSSHWrite(locales.Committing(), func(ctx context.Context) error {
		return repo.CommitStaged(ctx, expected, "SSH history cache written", prepared.Token)
	}, nil)
	drain()
	assertReload(2)

	nativeGit(t, dir, "commit", "--allow-empty", "-m", "SSH history cache refreshed")
	writeNativeFile(t, dir, "staged.txt", "staged\n")
	nativeGit(t, dir, "add", "staged.txt")
	writeNativeFile(t, dir, "working.txt", "working\n")
	for _, name := range []string{"staged.txt", "working.txt", "gone.txt"} {
		app.selectedFiles[nativeSelectionKey(true, name)] = true
		app.selectedFiles[nativeSelectionKey(false, name)] = true
	}
	app.insights.checked = time.Now()
	app.pathSearch.quickPaths = []nativeQuickPath{{}}
	app.refreshSSH()
	if !app.busy || !app.readOnlyBusy || app.status != locales.Refreshing() {
		t.Fatal("远端刷新应进入只读的刷新任务")
	}
	drain()
	want := map[string]bool{nativeSelectionKey(true, "staged.txt"): true, nativeSelectionKey(false, "working.txt"): true}
	if !maps.Equal(app.selectedFiles, want) {
		t.Fatalf("刷新未裁剪失效的文件勾选: %+v", app.selectedFiles)
	}
	assertReload(3)
}

func TestNativeSSHOpensSavedPathWithTrailingSpace(t *testing.T) {
	app, dir, updates := nativeSSHTestWorkspace(t)
	parent := t.TempDir()
	plain, spaced := filepath.Join(parent, "repo"), filepath.Join(parent, "repo ")
	nativeGit(t, dir, "init", "-b", "plain", plain)
	nativeGit(t, dir, "init", "-b", "spaced", spaced)
	spaced, err := filepath.EvalSymlinks(spaced)
	if err != nil {
		t.Fatal(err)
	}
	library := app.desktop.library
	repo := gitrepo.SSHWorkspace{Host: app.ssh.repo.Host, Path: spaced}
	library.library, err = library.service.manager.RememberSSH(t.Context(), repo, "")
	if err != nil {
		t.Fatal(err)
	}
	library.connectSSHRepository(repo)
	runBackgroundUpdates(t, updates, func() bool { return library.dialog == nil || library.dialog.problem != "" })
	if library.dialog != nil {
		t.Fatal(library.dialog.problem)
	}
	if current := app.desktop.active.ssh; current.repo != repo || current.snapshot.Branch != "spaced" {
		t.Fatalf("应原样打开保存的目录: %q, %q", current.repo.Path, current.snapshot.Branch)
	}
}

func TestNativeSSHRefreshReloadsMovedNonCurrentBranch(t *testing.T) {
	app, dir, updates := nativeSSHTestWorkspace(t)
	drain := func() {
		t.Helper()
		runBackgroundUpdates(t, updates, func() bool { return !app.busy && app.readTask == nil })
		if app.problem != "" {
			t.Fatal(app.problem)
		}
	}
	old := nativeGit(t, dir, "rev-parse", "HEAD")
	nativeGit(t, dir, "branch", "topic", old)
	nativeGit(t, dir, "commit", "--allow-empty", "-m", "new tip")
	head := nativeGit(t, dir, "rev-parse", "HEAD")
	app.refreshSSH()
	drain()
	app.switchSSH("refs/heads/topic")
	drain()
	if len(app.history) == 0 || app.history[0].Hash != old {
		t.Fatal("未建立旧分支历史缓存")
	}
	app.switchSSH("screen:sshChanges")
	drain()
	nativeGit(t, dir, "branch", "-f", "topic", "HEAD")
	app.refreshSSH()
	drain()
	app.switchSSH("refs/heads/topic")
	drain()
	if app.ssh.snapshot.Head != head || len(app.history) == 0 || app.history[0].Hash != head {
		t.Fatalf("当前 HEAD 不变时应重新读取已移动的分支: %+v", app.history)
	}
}

func TestNativeSSHCommitSelectionWaitsForSuccessfulRead(t *testing.T) {
	app, dir, updates := nativeSSHTestWorkspace(t)
	app.screen = "sshHistory"
	current := app.ssh.snapshot.Head
	nativeGit(t, dir, "commit", "--allow-empty", "-m", "empty commit")
	next := nativeGit(t, dir, "rev-parse", "HEAD")
	const missing = "invalid-hash"
	app.history = []gitrepo.Commit{{Hash: current}, {Hash: missing}, {Hash: next}}
	app.historySelected, app.commitHash = 0, current
	app.commitFiles = []gitrepo.CommitFile{{Path: "hello.txt"}}
	app.loadSSHCommit(missing, "")
	request := app.readTask
	if app.historySelected != 0 || request == nil || request.kind != nativeReadCommit {
		t.Fatal("提交尚未读取成功时应保留原行高亮")
	}
	app.selectCommitFile("hello.txt")
	if app.readTask != request {
		t.Fatal("提交文件点击取消了正在进行的提交读取")
	}
	runBackgroundUpdates(t, updates, func() bool { return app.readTask == nil })
	if app.problem == "" || app.commitHash != current || app.historySelected != 0 {
		t.Fatalf("提交读取失败后应保留原选择，行 %d，提交 %s: %q", app.historySelected, app.commitHash, app.problem)
	}
	app.dialog = nil
	app.loadSSHCommit(next, "")
	runBackgroundUpdates(t, updates, func() bool { return app.readTask == nil })
	if app.problem != "" || app.commitHash != next || app.historySelected != 2 || len(app.commitFiles) != 0 {
		t.Fatalf("应在读取成功后选中无文件变更的提交，行 %d，提交 %s: %q", app.historySelected, app.commitHash, app.problem)
	}
}

func TestNativeSSHChooseChangeFilePreservesRename(t *testing.T) {
	app, dir, updates := nativeSSHTestWorkspace(t)
	const renamed = "renamed.txt"
	nativeGit(t, dir, "mv", "hello.txt", renamed)
	nativeGit(t, dir, "config", "status.renames", "true")
	nativeGit(t, dir, "config", "diff.renames", "false")
	snapshot, refs, err := app.ssh.repo.Snapshot(t.Context())
	if err != nil || len(snapshot.Files) != 1 || snapshot.Files[0].OriginalPath != "hello.txt" {
		t.Fatalf("测试仓库未识别重命名: %+v, %v", snapshot.Files, err)
	}
	app.ssh.update(snapshot, refs)
	app.chooseChangeFile(gitrepo.File{Path: renamed}, true)
	runBackgroundUpdates(t, updates, func() bool { return app.readTask == nil })
	if app.problem != "" || !strings.Contains(app.diff.Text, "rename from hello.txt") ||
		app.diff.Old == nil || app.diff.Old.Path != "hello.txt" || app.diff.New == nil || app.diff.New.Path != renamed {
		t.Fatalf("从路径定位暂存重命名时丢失源路径: %+v, %q", app.diff, app.problem)
	}
}

func TestNativeSSHRelatedWorktreePreservesUnavailableLibrary(t *testing.T) {
	desktop, _, _, presented := desktopFixture(t)
	app := desktop.newApp()
	t.Cleanup(app.cancel)
	app.ssh = &nativeSSHWorkspace{repo: gitrepo.SSHWorkspace{Host: "fixture", Path: "/repo"}}
	library := desktop.library
	library.group = "team"
	dialog := &nativeDialog{title: "未保存的表单"}
	for _, scenario := range []struct {
		name         string
		busy         bool
		dialog       *nativeDialog
		checkingQuit bool
		quitting     bool
	}{
		{name: "busy", busy: true},
		{name: "dialog", dialog: dialog},
		{name: "checking quit", checkingQuit: true},
		{name: "quitting", quitting: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			library.busy, library.dialog = scenario.busy, scenario.dialog
			desktop.checkingQuit, desktop.quitting = scenario.checkingQuit, scenario.quitting
			before := len(*presented)
			app.openRelatedWorktree("/linked")
			if library.group != "team" || library.remoteLibrary || library.dialog != scenario.dialog {
				t.Fatal("打开远端工作树修改了库窗口现有的分组或弹窗")
			}
			if (scenario.checkingQuit || scenario.quitting) && len(*presented) != before {
				t.Fatal("退出期间不应显示库窗口")
			}
		})
	}
}

func TestSSHStatusRates(t *testing.T) {
	initial := sshStatusSample{gitrepo.SSHHostStats{Interface: "eth0", Received: 100, Transmitted: 200}, time.Now()}
	sample := initial
	sample.at = initial.at.Add(5 * time.Second)
	sample.Received += 640000
	sample.Transmitted += 180000
	if down, up := sample.rates(initial); down != "128 KB/s" || up != "36 KB/s" {
		t.Fatalf("网速错误: %s / %s", down, up)
	}
	for _, previous := range []sshStatusSample{{}, sample, {SSHHostStats: gitrepo.SSHHostStats{Interface: "wlan0"}, at: initial.at},
		{SSHHostStats: gitrepo.SSHHostStats{Interface: "eth0", Transmitted: sample.Transmitted + 1}, at: initial.at}} {
		if down, up := sample.rates(previous); down != "" || up != "" {
			t.Fatalf("无可比基线却显示速率: %s / %s", down, up)
		}
	}
}

func TestSSHStatsFocusLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	shim := "#!/bin/sh\ncat >/dev/null\nprintf 'load 0.42 0.40 0.38\\ncpus 4\\nnet eth0 1234 5678\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(shim), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	updates := make(chan func(), 8)
	state := &nativeSSHWorkspace{repo: gitrepo.SSHWorkspace{Host: "fixture"}}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	app := &nativeApp{ctx: ctx, ssh: state, post: func(update func()) { updates <- update }}
	next := func() func() {
		t.Helper()
		select {
		case update := <-updates:
			return update
		case <-ctx.Done():
			t.Fatal("没有收到前台采样")
			return nil
		}
	}
	app.startSSHStats()
	app.startSSHStats()
	next()()
	if state.stats.Interface != "eth0" || state.down != "" {
		t.Fatal("首个样本应显示网卡并等待速率基线")
	}
	next()()
	if state.up != "0 B/s" || state.down != "0 B/s" {
		t.Fatal("第二个有效样本应显示零流量")
	}
	app.stopSSHStats()
	if state.up != "0 B/s" || state.stopStats != nil {
		t.Fatal("切到后台时应暂停且保留上次读数")
	}
	app.startSSHStats()
	stale := next()
	app.stopSSHStats()
	stale()
	if state.down != "0 B/s" {
		t.Fatal("失焦后不应应用已经排队的旧样本")
	}
	app.startSSHStats()
	next()()
	app.stopSSHStats()
	if state.down != "" || state.stats.Load[0] != 0.42 {
		t.Fatal("重新聚焦应建立新的采样基线")
	}
}

func checkSSHWorkspaceWindow(t *testing.T, host string) {
	t.Helper()
	desktop, fixture, updates, _ := desktopFixture(t)
	remoteHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(remoteHome, "sample-repo")
	if err := os.Rename(fixture, path); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".config", "projects", "sandbox", "tools"} {
		if err := os.Mkdir(filepath.Join(remoteHome, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_TEST_REMOTE_HOME", remoteHome)
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	config := "Host dev-preview " + host + "\nHost staging\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	writeNativeFile(t, path, "hello.txt", "staged\n")
	nativeGit(t, path, "add", "hello.txt")
	writeNativeFile(t, path, "hello.txt", "working\n")
	writeNativeFile(t, path, "other.txt", "new\n")
	library := ui.NewTester(desktop.library.view, 1024, 680)
	if err := library.Click(locales.RemoteRepositories()); err != nil {
		t.Fatal(err)
	}
	chooseHost := func(capture bool) *nativeDialog {
		t.Helper()
		library.Frame()
		if err := library.Click(locales.ConnectSshRepository()); err != nil {
			t.Fatal(err)
		}
		chooser := desktop.library.dialog
		if chooser == nil {
			t.Fatal("SSH 主机选择器未打开")
		}
		runBackgroundUpdates(t, updates, func() bool { return chooser.cancel == nil })
		library.Frame()
		if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); capture && dir != "" {
			saveNativeScreenshot(t, library, dir, "ssh-host-picker.png")
		}
		library.Type("DEV")
		if !library.HasText(host) || !library.HasText("dev-preview") || library.HasText("staging") {
			t.Fatal("输入应过滤已配置的 SSH 主机")
		}
		if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); capture && dir != "" {
			library.SetDark(true)
			library.SetSize(640, 430)
			saveNativeScreenshot(t, library, dir, "ssh-host-picker-dark.png")
			library.SetSize(1024, 680)
			library.SetDark(false)
		}
		library.Key(0, ui.KeyDown)
		library.Key(0, ui.KeyEnter)
		form := desktop.library.dialog
		if form == nil || form == chooser || !library.HasText(host) {
			t.Fatal("方向键与回车应进入选中主机的仓库选择器")
		}
		return form
	}
	form := chooseHost(true)
	checkPath := func(want string) {
		t.Helper()
		library.Frame()
		field, found := library.AccessByRole(ui.RoleTextField, locales.SshWorkspacePath())
		if !found || field.Value != want || form.problem != "" {
			t.Fatalf("远端路径应为 %q，实际为 %q，错误 %q", want, field.Value, form.problem)
		}
	}
	runBackgroundUpdates(t, updates, func() bool { return form.cancel == nil })
	checkPath(remoteHome)
	library.SetSize(420, 430)
	library.SetDark(true)
	for _, name := range []string{locales.SshParentDirectory(), locales.BrowseSshDirectory(), locales.Open()} {
		button, found := library.AccessByRole(ui.RoleButton, name)
		if !found || button.Bounds.W <= 0 || button.Offscreen {
			t.Fatalf("紧凑窗口中缺少可用控件 %q", name)
		}
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, library, dir, "ssh-repository-picker-dark.png")
	}
	library.SetSize(1024, 680)
	library.SetDark(false)
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, library, dir, "ssh-repository-picker.png")
	}
	if err := library.Click(filepath.Base(path)); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return form.cancel == nil })
	checkPath(path)
	if err := library.Click(locales.SshParentDirectory()); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return form.cancel == nil })
	checkPath(remoteHome)
	if err := library.Click(filepath.Base(path)); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return form.cancel == nil })
	checkPath(path)
	if err := library.Click(locales.Open()); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return desktop.library.dialog == nil || form.problem != "" })
	if form.problem != "" {
		t.Fatal(form.problem)
	}
	window := desktop.active
	if window == desktop.library || desktop.library.screen != "library" || window.repository != nil || window.ssh == nil {
		t.Fatal("远端仓库应使用独立窗口，并与本地 Git 操作隔离")
	}
	tester := ui.NewTester(window.view, 1024, 680)
	if !tester.HasText(locales.SshHostLoad("—")) || library.HasText(locales.SshHostLoad("—")) {
		t.Fatal("负载占位应只出现在 SSH 仓库窗口")
	}
	window.ssh.stats = gitrepo.SSHHostStats{HasLoad: true, Load: [3]float64{0.42, 0.40, 0.38}, CPUs: 4, Interface: "eth0"}
	window.ssh.down, window.ssh.up = "128 KB/s", "36 KB/s"
	for _, dark := range []bool{false, true} {
		tester.SetDark(dark)
		tester.Frame()
		if !tester.HasText(locales.SshHostLoad("0.42")) || !tester.HasText("↓ 128 KB/s   ↑ 36 KB/s") {
			t.Fatal("紧凑窗口应同时显示主机负载和双向网速")
		}
	}
	tester.SetDark(false)
	finish := func() {
		runBackgroundUpdates(t, updates, func() bool { return !window.busy && window.readTask == nil })
		tester.Frame()
		if window.problem != "" {
			t.Fatal(window.problem)
		}
	}
	finish()
	if !strings.Contains(window.diff.Text, "+working") {
		t.Fatalf("未显示工作区 Diff: %q", window.diff.Text)
	}
	if err := tester.Click(locales.FullFile()); err != nil {
		t.Fatal(err)
	}
	if !window.fileViewer.full || window.diff.Old == nil || window.diff.Old.Text != "staged\n" ||
		window.diff.New == nil || window.diff.New.Text != "working\n" {
		t.Fatal("远程工作区 Diff 未提供两侧全文")
	}
	if err := tester.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	if !window.staged || !strings.Contains(window.diff.Text, "+staged") {
		t.Fatalf("未打开暂存版本: %q", window.diff.Text)
	}
	if err := tester.Click(locales.FileDiff()); err != nil {
		t.Fatal(err)
	}
	window.navigateDiffHunk(0)
	tester.Frame()
	tester.Key(0, ui.KeyF7)
	if !tester.HasText(locales.NextDiffFileHint()) {
		t.Fatal("远程 Diff 的 F7 未提示下一个文件")
	}
	tester.Key(0, ui.KeyF7)
	finish()
	if window.staged || window.selectedFile != "hello.txt" || !strings.Contains(window.diff.Text, "+working") {
		t.Fatal("F7 未打开同名的未暂存变更")
	}
	window.fileQuery = "other"
	tester.Frame()
	if entries := window.orderedDiffFiles(); len(entries) != 1 || entries[0].path != "other.txt" {
		t.Fatalf("远程 Diff 导航未遵循文件筛选: %v", entries)
	}
	if err := tester.Click("other.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	if window.selectedFile != "other.txt" || !strings.Contains(window.diff.Text, "+new") {
		t.Fatal("未跟踪文件未按选择加载")
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "ssh-changes.png")
	}
	window.fileQuery = ""
	if err := tester.Click(locales.BrowseFile()); err != nil {
		t.Fatal(err)
	}
	finish()
	if window.screen != "files" || window.browser.file != "other.txt" || window.browser.viewer.sources[1].Text != "new\n" {
		t.Fatal("远程 Diff 未跳到工作区文件预览")
	}
	if err := tester.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	if source := window.browser.viewer.sources[1]; source == nil || source.Text != "working\n" {
		t.Fatal("远程文件浏览未打开工作区原文")
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "ssh-browse-files.png")
	}
	if err := tester.Click(locales.FileHistory()); err != nil {
		t.Fatal(err)
	}
	finish()
	if window.screen != "sshHistory" || window.ssh.historyFile != "hello.txt" || len(window.history) != 1 {
		t.Fatal("未打开远程文件历史")
	}
	if err := tester.Click(locales.Insights()); err != nil {
		t.Fatal(err)
	}
	finish()
	if window.screen != "insights" || window.insights.result == nil || window.insights.result.Commits != 1 {
		t.Fatal("未显示远程仓库洞察")
	}
	if err := tester.Click(locales.InsightsDays("7")); err != nil {
		t.Fatal(err)
	}
	finish()
	if len(window.insights.result.Days) != 7 {
		t.Fatal("洞察日期范围未更新")
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "ssh-insights.png")
	}
	window.prefs.SidebarItems.Insights = false
	window.reconcileSidebar()
	finish()
	if window.screen != "sshChanges" || tester.HasText(locales.Insights()) {
		t.Fatal("关闭洞察后应回到远程文件变更并隐藏入口")
	}
	if err := tester.Click(locales.CommitHistory()); err != nil {
		t.Fatal(err)
	}
	finish()
	if window.screen != "sshHistory" || len(window.history) != 1 || len(window.commitFiles) != 1 || len(window.diffViews) != 1 {
		t.Fatalf("提交图谱或逐文件 Diff 未加载: %s %d %d %d", window.screen, len(window.history), len(window.commitFiles), len(window.diffViews))
	}
	item, found := tester.AccessByRole(ui.RoleTreeItem, "main")
	if !found || item.Offscreen {
		t.Fatal("侧栏未显示远端工作区的 main 分支")
	}
	tester.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
	finish()
	if window.ssh.ref != "refs/heads/main" {
		t.Fatal("分支未筛选历史")
	}
	if err := tester.Click(locales.Refresh()); err != nil {
		t.Fatal(err)
	}
	finish()
	if err := tester.Click(locales.GoToChangedFile()); err != nil {
		t.Fatal(err)
	}
	tester.Type("hello.txt")
	tester.Key(0, ui.KeyEnter)
	finish()
	if window.commitFile != "hello.txt" || window.dialog != nil {
		t.Fatal("远程提交未使用变更文件查找")
	}
	if err := tester.Click(locales.Search()); err != nil {
		t.Fatal(err)
	}
	window.historyQuery = "初始"
	window.executeSearch()
	finish()
	if !window.historyLoaded || window.historyResult.query != "初始" || len(window.history) != 1 {
		t.Fatal("远程提交搜索未执行")
	}
	if err := tester.Click(locales.CommitHistory()); err != nil {
		t.Fatal(err)
	}
	finish()
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, dir, "ssh-history.png")
	}
	if err := tester.Click(locales.BackToRepositories()); err != nil {
		t.Fatal(err)
	}
	if desktop.active != desktop.library {
		t.Fatal("返回入口未激活仓库库")
	}
	library.Frame()
	if err := library.Click(filepath.Base(path)); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return desktop.library.dialog == nil })
	if desktop.active != window || len(desktop.repositories) != 1 || len(desktop.library.library.SSHRepositories) != 1 {
		t.Fatal("重复打开远端路径应复用原窗口")
	}
	if err := tester.Click(locales.BackToRepositories()); err != nil {
		t.Fatal(err)
	}
	form = chooseHost(false)
	if form.cancel != nil {
		t.Fatal("选中已有记录的主机应先显示已保存仓库")
	}
	if err := library.Click(path); err != nil {
		t.Fatal(err)
	}
	runBackgroundUpdates(t, updates, func() bool { return desktop.library.dialog == nil })
	if desktop.library.dialog != nil || desktop.active != window {
		t.Fatal("点击已保存仓库应直接回到原窗口")
	}
	alias := filepath.Join(path, "subdir")
	if err := os.Mkdir(alias, 0700); err != nil {
		t.Fatal(err)
	}
	form = &nativeDialog{}
	desktop.library.dialog = form
	desktop.library.openSSHRepository(form, gitrepo.SSHWorkspace{Host: host, Path: alias})
	runBackgroundUpdates(t, updates, func() bool { return desktop.library.dialog == nil })
	if desktop.active != window || len(desktop.repositories) != 1 || len(desktop.library.library.SSHRepositories) != 1 {
		t.Fatal("从子目录打开应复用规范工作树的窗口和列表记录")
	}
}

func TestNativeSSHMergeParentComparison(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nexec sh -s\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	app, path, nextUpdate := nativeFixture(t)
	finish := func() {
		t.Helper()
		for app.readTask != nil {
			nextUpdate()
		}
		if app.problem != "" {
			t.Fatal(app.problem)
		}
	}
	nativeGit(t, path, "switch", "-c", "topic")
	writeNativeFile(t, path, "topic.txt", "topic change\n")
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "topic")
	second := nativeGit(t, path, "rev-parse", "HEAD")
	nativeGit(t, path, "switch", "main")
	writeNativeFile(t, path, "hello.txt", "main change\n")
	nativeGit(t, path, "commit", "-am", "main")
	first := nativeGit(t, path, "rev-parse", "HEAD")
	nativeGit(t, path, "merge", "--no-ff", "topic")
	merge := nativeGit(t, path, "rev-parse", "HEAD")
	nativeGit(t, path, "tag", "merged", merge)
	repo := gitrepo.SSHWorkspace{Host: "fixture", Path: path}
	snapshot, refs, err := repo.Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	app.repository, app.writable = nil, false
	app.ssh = &nativeSSHWorkspace{repo: repo}
	app.ssh.update(snapshot, refs)
	app.startSSHHistory("", "")
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	if app.commitHash != merge || app.commitFile != "topic.txt" || len(app.commitFiles) != 1 ||
		app.diff.Old == nil || app.diff.Old.Revision != first {
		t.Fatalf("默认父提交的文件或 Diff 不正确: %v %+v", app.commitFiles, app.diff)
	}
	if err := tester.Click(locales.ComparisonBase() + " · " + shortHash(first)); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("2 · " + shortHash(second)); err != nil {
		t.Fatal(err)
	}
	finish()
	if app.commitParent != second || app.commitFile != "hello.txt" || len(app.commitFiles) != 1 ||
		app.diff.Old == nil || app.diff.Old.Revision != second || app.diff.New == nil || app.diff.New.Text != "main change\n" {
		t.Fatalf("切换第二父提交未更新文件或 Diff: %v %+v", app.commitFiles, app.diff)
	}
	if err := tester.Click(shortHash(first)); err != nil {
		t.Fatal(err)
	}
	finish()
	if app.commitHash != first || app.commitParent != "" {
		t.Fatal("点击父提交 ID 未切换历史")
	}
	app.switchSSH("refs/tags/merged")
	finish()
	if app.commitHash != merge || app.ssh.ref != "refs/tags/merged" {
		t.Fatal("标签入口未加载对应提交")
	}
	app.compareCommitWithHead(first)
	finish()
	if app.comparison == nil || app.comparison.result == nil || app.comparison.result.From != first ||
		app.comparison.result.Target != merge || app.comparison.file != "topic.txt" {
		t.Fatalf("未进入远程版本比较: %+v", app.comparison)
	}
}

func TestNativeSSHWorkspaceKeepsConnectionOnFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SSH 替身需要 POSIX shell")
	}
	bin := t.TempDir()
	shim := "#!/bin/sh\nprintf 'connection refused\\n' >&2\nexit 255\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(shim), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	app, _, finish := nativeFixture(t)
	app.showLibrary()
	tester := ui.NewTester(app.view, 1024, 680)
	if err := tester.Click(locales.RemoteRepositories()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.ConnectSshRepository()); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	tester.Type("dev@manual")
	tester.Key(0, ui.KeyEnter)
	form := app.dialog
	if form == nil || !tester.HasText("dev@manual") {
		t.Fatal("没有 SSH 配置时仍应允许手动输入 user@host")
	}
	finish()
	tester.Frame()
	tester.Type("/srv/demo")
	tester.Key(0, ui.KeyEnter)
	finish()
	tester.Frame()
	field, found := tester.AccessByRole(ui.RoleTextField, locales.SshWorkspacePath())
	if app.dialog != form || form.problem == "" || form.blocked || !found || field.Value != "/srv/demo" {
		t.Fatal("连接失败后应保留可重试的连接表单和远端路径")
	}
	if err := tester.Click(locales.ChangeSshHost()); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.dialog == nil || app.dialog == form || !tester.HasText(locales.NoSshHosts()) {
		t.Fatal("更换主机应返回选择器并显示空状态")
	}
	tester.Key(0, ui.KeyEscape)
	if app.dialog != nil || app.screen != "library" {
		t.Fatal("关闭后未回到仓库列表")
	}
}
