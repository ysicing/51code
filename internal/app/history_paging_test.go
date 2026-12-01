// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ysicing/51code/internal/gitrepo"

	"github.com/egoist/mygo/ui"
)

func nativePagedHistoryFixture(t *testing.T, count int) (*nativeApp, string, func()) {
	t.Helper()
	app, path, finish := nativeFixture(t)
	writeNativePagedHistory(t, path, count)
	app.refresh()
	finish()
	app.switchWorkspace("history")
	app.searchHistory(false)
	finish()
	return app, path, finish
}

func writeNativePagedHistory(t *testing.T, path string, count int) {
	t.Helper()
	root := nativeGit(t, path, "rev-parse", "HEAD")
	var stream strings.Builder
	for index := range count {
		subject := fmt.Sprintf("分页提交 %05d", index)
		fmt.Fprintf(&stream, "commit refs/heads/main\nmark :%d\ncommitter Native Test <native@example.test> %d +0000\ndata %d\n%s\n",
			index+1, 1800000000+index, len(subject), subject)
		if index == 0 {
			fmt.Fprintf(&stream, "from %s\n\n", root)
		} else {
			fmt.Fprintf(&stream, "from :%d\n\n", index)
		}
	}
	command := exec.Command("git", "-C", path, "fast-import", "--quiet")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "GIT_") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	command.Stdin = strings.NewReader(stream.String())
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("import history: %v\n%s", err, output)
	}
}

func assertNativeHistoryHashes(t *testing.T, app *nativeApp, want []string) {
	t.Helper()
	got := make([]string, len(app.history))
	for index, commit := range app.history {
		got[index] = commit.Hash
	}
	if !slices.Equal(got, want) || app.historyMore || app.problem != "" {
		first := 0
		for first < min(len(got), len(want)) && got[first] == want[first] {
			first++
		}
		t.Fatalf("续载未使用首屏的历史：首个差异行=%d，读取=%d，预期=%d，仍可续载=%t，错误=%q",
			first, len(got), len(want), app.historyMore, app.problem)
	}
}

func TestNativeHistoryPagingKeepsRevisionSnapshot(t *testing.T) {
	for _, move := range []string{"新增提交", "分支回退", "其他引用变化"} {
		t.Run(move, func(t *testing.T) {
			app, path, finish := nativePagedHistoryFixture(t, 110)
			want := strings.Fields(nativeGit(t, path, "rev-list", "--topo-order", "HEAD"))
			switch move {
			case "新增提交":
				nativeGit(t, path, "commit", "--allow-empty", "-m", "新提交")
			case "分支回退":
				nativeGit(t, path, "update-ref", "refs/heads/main", "HEAD~1")
			case "其他引用变化":
				root := nativeGit(t, path, "rev-parse", "HEAD~110")
				tree := nativeGit(t, path, "rev-parse", root+"^{tree}")
				other := nativeGit(t, path, "commit-tree", tree, "-p", root, "-m", "其他分支提交")
				nativeGit(t, path, "update-ref", "refs/heads/other", other)
			}
			app.searchHistory(true)
			finish()
			assertNativeHistoryHashes(t, app, want)

			app.searchHistory(false)
			finish()
			app.searchHistory(true)
			finish()
			want = strings.Fields(nativeGit(t, path, "rev-list", "--topo-order", "--all"))
			assertNativeHistoryHashes(t, app, want)
		})
	}
}

func pruneNativeHistoryTip(t *testing.T, path string) []string {
	t.Helper()
	nativeGit(t, path, "update-ref", "refs/heads/main", "HEAD~5")
	nativeGit(t, path, "commit", "--allow-empty", "-m", "改写后的提交")
	nativeGit(t, path, "reflog", "expire", "--expire=now", "--expire-unreachable=now", "--all")
	nativeGit(t, path, "gc", "--prune=now")
	return strings.Fields(nativeGit(t, path, "rev-list", "--topo-order", "HEAD"))
}

func TestNativeHistoryRetryRefreshesPrunedSnapshot(t *testing.T) {
	app, path, finish := nativePagedHistoryFixture(t, 110)
	previous := slices.Clone(app.history)
	want := pruneNativeHistoryTip(t, path)

	app.searchHistory(true)
	finish()
	if !app.historyPagePaused || app.problem == "" || !slices.EqualFunc(app.history, previous, func(a, b gitrepo.Commit) bool {
		return a.Hash == b.Hash
	}) {
		t.Fatal("原起点不可用时应保留已读历史")
	}
	dismissNativeError(t, app)

	app.searchHistory(true)
	finish()
	if app.problem != "" || len(app.history) != 100 || app.history[0].Hash != want[0] {
		t.Fatalf("重试未刷新历史起点：%q", app.problem)
	}
	app.searchHistory(true)
	finish()
	assertNativeHistoryHashes(t, app, want)
}

func TestNativeHistoryScrollLoadsBatchesWithoutMovingReadingPosition(t *testing.T) {
	app, _, finish := nativePagedHistoryFixture(t, 1250)
	app.selectCommit(app.history[2].Hash)
	finish()
	hash, diff, list := app.commitHash, app.diff.Text, app.historyList
	tester := ui.NewTester(app.view, 1024, 680)
	if tester.HasText("加载更多") || len(app.history) != 100 || app.readTask != nil {
		t.Fatal("首屏应只读取 100 条且不显示加载更多")
	}
	for _, page := range []struct{ row, count int }{{80, 600}, {580, 1100}, {1080, 1251}} {
		app.historyList.ScrollTo(page.row, ui.Start)
		tester.Frame()
		first, _ := app.historyList.Visible()
		if app.readTask == nil || app.busy {
			t.Fatal("接近列表底部未启动局部续载")
		}
		table, found := tester.Access("提交历史表格")
		if !found || table.Disabled {
			t.Fatal("续载期间不能禁用历史表格")
		}
		finish()
		tester.Frame()
		after, _ := app.historyList.Visible()
		if len(app.history) != page.count || app.commitHash != hash || app.diff.Text != diff ||
			app.historySelected != 2 || app.historyList != list || after != first {
			t.Fatalf("续载改变了阅读上下文: count=%d want=%d first=%d after=%d", len(app.history), page.count, first, after)
		}
	}
	app.historyList.ScrollToEnd()
	tester.Frame()
	if app.historyMore || app.readTask != nil || tester.HasText("加载更多") {
		t.Fatal("到达末尾后仍继续请求")
	}
	seen := make(map[string]bool)
	for _, commit := range app.history {
		if seen[commit.Hash] {
			t.Fatal("续载出现重复提交")
		}
		seen[commit.Hash] = true
	}
}

func TestNativeHistoryScrollFailureWaitsForRetry(t *testing.T) {
	app, path, finish := nativePagedHistoryFixture(t, 150)
	tester := ui.NewTester(app.view, 1024, 680)
	metadata, held := filepath.Join(path, ".git"), filepath.Join(path, ".git-held")
	if err := os.Rename(metadata, held); err != nil {
		t.Fatal(err)
	}
	app.historyList.ScrollTo(80, ui.Start)
	tester.Frame()
	if app.readTask == nil {
		t.Fatal("未启动续载")
	}
	finish()
	tester.Frame()
	if len(app.history) != 100 || app.problem == "" || app.readTask != nil || !tester.HasText("重试") {
		t.Fatal("失败后应保留结果并等待手动重试")
	}
	for range 3 {
		tester.Frame()
	}
	if app.readTask != nil {
		t.Fatal("续载失败后陷入自动重试")
	}
	dismissNativeError(t, app)
	tester.Frame()
	if err := os.Rename(held, metadata); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("重试"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.problem != "" || len(app.history) != 151 || app.historyMore || tester.HasText("重试") {
		t.Fatal("重试后没有恢复正常分页")
	}
}

func TestNativeHistoryScrollCancelKeepsLoadedRows(t *testing.T) {
	app, _, finish := nativePagedHistoryFixture(t, 650)
	tester := ui.NewTester(app.view, 1024, 680)
	app.historyList.ScrollTo(80, ui.Start)
	tester.Frame()
	if app.readTask == nil || !tester.HasText("取消") {
		t.Fatal("续载没有局部取消入口")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.readTask != nil || len(app.history) != 100 || !tester.HasText("重试") {
		t.Fatal("取消后没有保留已读数据并暂停续载")
	}
	if err := tester.Click("重试"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if len(app.history) != 600 || !app.historyMore {
		t.Fatal("取消后无法重试续载")
	}
}

func TestNativeHistoryScrollRejectsObsoletePage(t *testing.T) {
	app, _, finish := nativePagedHistoryFixture(t, 650)
	tester := ui.NewTester(app.view, 1024, 680)
	app.historyList.ScrollTo(80, ui.Start)
	tester.Frame()
	if app.readTask == nil {
		t.Fatal("未启动续载")
	}
	app.historyQuery = "分页提交 00000"
	app.historyFilter.CurrentBranch = true
	app.searchHistory(false)
	finish()
	finish()
	tester.Frame()
	if len(app.history) != 1 || app.history[0].Subject != "分页提交 00000" || app.historyMore ||
		app.historyResult.query != app.historyQuery || !app.historyResult.filter.CurrentBranch {
		t.Fatal("过期续载结果混入新条件")
	}
}
