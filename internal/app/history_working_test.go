// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestNativeHistoryWorkingConflictDiffLayouts(t *testing.T) {
	app, path, finish := nativeFixture(t)
	version := func(side string) string {
		return side + " A\n" + strings.Repeat("shared\n", 45) + side + " B\n" + strings.Repeat("footer\n", 20)
	}
	writeNativeFile(t, path, "hello.txt", version("base"))
	writeNativeFile(t, path, ".gitattributes", "hello.txt conflict-marker-size=4\n")
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "base")
	nativeGit(t, path, "config", "merge.conflictStyle", "diff3")
	nativeGit(t, path, "switch", "-c", "incoming")
	writeNativeFile(t, path, "hello.txt", version("incoming"))
	nativeGit(t, path, "commit", "-am", "incoming")
	nativeGit(t, path, "switch", "main")
	writeNativeFile(t, path, "hello.txt", version("current"))
	nativeGit(t, path, "commit", "-am", "current")
	if err := exec.Command("git", "-C", path, "merge", "incoming").Run(); err == nil {
		t.Fatal("expected conflict")
	}
	index := nativeGit(t, path, "ls-files", "-u")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	tester := ui.NewTester(app.view, 1800, 900)
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.OpenConflictEditor()); !ok {
		t.Fatal("冲突预览缺少解决冲突入口")
	}
	preview := app.conflictPreview
	if preview == nil || len(preview.anchors) != 2 || preview.layout != editor.DiffSplit ||
		!strings.Contains(preview.split.Old.String(), "current B") || !strings.Contains(preview.split.New.String(), "incoming B") {
		t.Fatalf("未显示两个冲突块的当前与传入版本：%s", app.diff.Text)
	}
	app.fileViewer.full = true
	tester.Key(0, ui.KeyF7)
	tester.Frame()
	checkPosition := func() {
		t.Helper()
		tester.Frame()
		tester.Frame()
		scroll, height := preview.viewport()
		y := preview.top(1) - scroll
		if y < -1 || y >= height || preview.visibleBlock() != 1 {
			t.Fatalf("布局 %d 切换后第二块不可见，位置 %.1f，高度 %.1f，滚动 %.1f", preview.layout, y, height, scroll)
		}
	}
	checkPosition()
	tester.Key(ui.Shift, ui.KeyF7)
	tester.Frame()
	if preview.visibleBlock() != 0 {
		t.Fatal("Shift+F7 没有退回第一个冲突块")
	}
	tester.Key(0, ui.KeyF7)
	checkPosition()
	tester.SetSize(1024, 680)
	checkPosition()
	if preview.layout != editor.DiffUnified || strings.ContainsAny(preview.unified.state.Buffer.String(), "<>|=") ||
		strings.Contains(preview.unified.state.Buffer.String(), "base B") || strings.Count(preview.unified.state.Buffer.String(), "shared\n") != 45 {
		t.Fatal("紧凑窗口没有自动切换为统一视图")
	}
	for _, mode := range []struct {
		label  string
		layout editor.DiffLayout
		image  string
	}{{locales.SplitDiff(), editor.DiffSplit, "conflict-history-split.png"}, {locales.UnifiedDiff(), editor.DiffUnified, "conflict-history-unified.png"}} {
		tester.SetSize(1600, 850)
		for _, label := range []string{locales.DiffLayout(), mode.label} {
			if err := tester.Click(label); err != nil {
				t.Fatal(err)
			}
		}
		checkPosition()
		if preview.layout != mode.layout {
			t.Fatalf("未应用手动布局 %s", mode.label)
		}
		restored := newNativeApp(app.service, app.stateFile)
		t.Cleanup(restored.cancel)
		if restored.diffLayoutLabel() != mode.label {
			t.Fatalf("重新读取偏好后丢失手动选择 %s", mode.label)
		}
		if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
			saveNativeScreenshot(t, tester, dir, mode.image)
		}
	}
	if app.conflict != nil || app.canApplyPatch() || index == "" || nativeGit(t, path, "ls-files", "-u") != index {
		t.Fatal("冲突预览必须保持只读")
	}
	app.fileViewer.full = false
	if err := tester.Click(locales.OpenConflictEditor()); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.screen != "changes" || app.conflict == nil || app.conflictBlocks.index != 1 {
		t.Fatal("解决冲突没有打开同一文件的第二块")
	}
	writeNativeFile(t, path, "hello.txt", version("current"))
	app.screen = "history"
	app.selectHistoryWorkingFile("hello.txt", false)
	finish()
	tester.Frame()
	if layout, ok := tester.Access(locales.DiffLayout()); !ok || !layout.Disabled || !tester.HasText(locales.EmptyComparison()) {
		t.Fatal("工作区已经与 HEAD 相同时应提示无差异，并禁用布局切换")
	}
}

func TestConflictPreviewEmptySidesAndFinalLine(t *testing.T) {
	for _, test := range []struct{ text, ours, theirs string }{
		{"<<<<<<< HEAD\n=======\nadded\n>>>>>>> topic", "", "added\n"},
		{"<<<<<<< HEAD\nremoved\n=======\n>>>>>>> topic\n", "removed\n", ""},
		{"<<<<<<< HEAD\r\none\r\n||||||| base\r\nold\r\n=======\r\ntwo\r\n>>>>>>> topic\r\nfooter", "one\nfooter", "two\nfooter"},
	} {
		diff := gitrepo.Diff{ConflictMarkerSize: 7, New: &gitrepo.FileContent{Path: "demo.txt", Text: test.text, Present: true}}
		preview := newConflictPreview(diff)
		if preview == nil || preview.split.Old.String() != test.ours || preview.split.New.String() != test.theirs {
			t.Fatalf("冲突两侧内容不匹配：%q", test.text)
		}
	}
}

func TestConflictPreviewKeepsSelectedBlockWhenBothAreVisible(t *testing.T) {
	const conflict = "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\n"
	app, _, _ := nativeFixture(t)
	app.prefs.DiffLayout = "unified"
	app.setDiff(gitrepo.Diff{ConflictMarkerSize: 7, New: &gitrepo.FileContent{
		Path: "demo.txt", Text: conflict + "shared\n" + conflict, Present: true,
	}})
	tester := ui.NewTester(app.fileDiffPanel, 800, 600)
	preview := app.conflictPreview
	for _, index := range []int{1, 0} {
		preview.unified.state.GoTo(editor.Pos{Line: preview.anchors[index].unifiedLine, Col: 1})
		if got := preview.visibleBlock(); got != index {
			t.Fatalf("选中第 %d 块后仍定位到第 %d 块", index+1, got+1)
		}
		app.prefs.DiffLayout = "split"
		tester.Frame()
		tester.Frame()
		if got := preview.visibleBlock(); got != index {
			t.Fatalf("切换布局后定位到第 %d 块，期望第 %d 块", got+1, index+1)
		}
		app.prefs.DiffLayout = "unified"
		tester.Frame()
		tester.Frame()
	}
}

func TestNativeHistoryWorkingFiles(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "暂存版本\n")
	nativeGit(t, path, "add", "hello.txt")
	writeNativeFile(t, path, "hello.txt", "工作区版本\n")
	writeNativeFile(t, path, "new.txt", "新文件内容\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	label := "未提交更改 · 2 个文件"
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if !app.historyWorking || app.commitHash != "" || app.staged || app.selectedFile != "hello.txt" ||
		!strings.Contains(app.diff.Text, "+工作区版本") || !strings.Contains(app.diff.Text, "-暂存版本") {
		t.Fatalf("未展示未暂存差异: working=%v staged=%v diff=%s", app.historyWorking, app.staged, app.diff.Text)
	}
	row, ok := tester.AccessByRole(ui.RoleRow, label)
	if !ok || !row.Selected || row.Bounds.H > compactHistoryRowHeight(t) {
		t.Fatalf("工作区状态行未紧凑选中: %+v", row)
	}
	if !tester.HasText("已暂存文件") || !tester.HasText("未暂存文件") {
		t.Fatal("缺少文件分组")
	}
	if err := tester.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if !app.staged || !strings.Contains(app.diff.Text, "+暂存版本") || strings.Contains(app.diff.Text, "工作区版本") {
		t.Fatalf("已暂存差异混入工作区内容: %s", app.diff.Text)
	}
	if err := tester.Click("new.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.staged || !strings.Contains(app.diff.Text, "新文件内容") {
		t.Fatalf("未跟踪文件未显示: %s", app.diff.Text)
	}
	if directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); directory != "" {
		saveNativeScreenshot(t, tester, directory, "native-history-working-light.png")
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, directory, "native-history-working-dark.png")
	}
	app.fileQuery, app.fileFilter = "hidden", "tracked"
	if err := tester.Click("前往文件变更"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.screen != "changes" || app.historyWorking || app.selectedFile != "new.txt" || app.filesFiltered() ||
		!strings.Contains(app.diff.Text, "新文件内容") {
		t.Fatal("前往文件变更没有保留所选文件")
	}
	if nativeGit(t, path, "diff", "--cached", "--name-only") != "hello.txt" {
		t.Fatal("查看工作区改变了暂存区")
	}
}

func TestNativeHistoryWorkingSelectionAndRefresh(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "修改内容\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	if err := tester.Click("初始提交"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.historySelected != 0 || app.commitHash != app.history[0].Hash {
		t.Fatal("状态行影响了真实提交的索引")
	}
	tester.Key(0, ui.KeyUp)
	finish()
	tester.Frame()
	if !app.historyWorking {
		t.Fatal("方向键未选择工作区行")
	}
	if err := tester.RightClick("未提交更改 · 1 个文件"); err != nil {
		t.Fatal(err)
	}
	if len(tester.Menu()) != 0 {
		t.Fatalf("工作区行出现提交操作菜单: %v", tester.Menu())
	}
	writeNativeFile(t, path, "hello.txt", "刷新后的内容\n")
	app.refresh()
	finish()
	tester.Frame()
	if !app.historyWorking || app.selectedFile != "hello.txt" || !strings.Contains(app.diff.Text, "刷新后的内容") {
		t.Fatal("刷新未保留工作区选择或更新差异")
	}
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "完成修改")
	app.refresh()
	finish()
	tester.Frame()
	if app.historyWorking || app.historyWorkingOffset() != 0 || app.commitHash != app.repository.snapshot.Head ||
		!strings.Contains(app.diff.Text, "刷新后的内容") || app.problem != "" {
		t.Fatalf("工作区清空后没有回到 HEAD: hash=%s problem=%s", app.commitHash, app.problem)
	}
	selected := app.commitHash
	writeNativeFile(t, path, "hello.txt", "再次修改\n")
	app.refresh()
	finish()
	tester.Frame()
	if app.historyWorking || app.commitHash != selected || app.historyWorkingOffset() != 1 {
		t.Fatal("新变更抢走了历史选择")
	}
	row, ok := tester.AccessByRole(ui.RoleRow, "完成修改")
	if !ok || !row.Selected {
		t.Fatal("插入状态行后没有保持所选提交")
	}
}

func TestNativeHistoryWorkingFiltersAndUnborn(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "尚未提交\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	app.historyQuery = "初始"
	app.searchHistory(false)
	finish()
	if app.historyWorking || app.historyWorkingOffset() != 0 || app.diff.Text != "" {
		t.Fatal("提交搜索仍显示工作区详情")
	}
	app.historyQuery, app.historyFile = "", "hello.txt"
	app.searchHistory(false)
	finish()
	if app.historyWorkingOffset() != 0 {
		t.Fatal("文件历史中仍显示工作区行")
	}
	app.historyFile = ""
	app.searchHistory(false)
	finish()
	app.historyOffset = 100
	if app.historyWorkingOffset() != 0 {
		t.Fatal("较早历史页中仍显示工作区行")
	}
	app.historyOffset = 0
	nativeGit(t, path, "checkout", "--orphan", "empty")
	nativeGit(t, path, "rm", "--cached", "-f", "hello.txt")
	app.historyFilter.CurrentBranch = true
	app.refresh()
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	if len(app.history) != 0 || app.repository.snapshot.Head != "" {
		t.Fatal("测试仓库应没有当前分支历史")
	}
	if err := tester.Click("未提交更改 · 1 个文件"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if !app.historyWorking || !strings.Contains(app.diff.Text, "尚未提交") {
		t.Fatal("尚无首次提交时无法查看工作区")
	}
}

func TestNativeHistoryWorkingGraphTargetsHEAD(t *testing.T) {
	commits := []gitrepo.Commit{
		{Hash: "other", Parents: []string{"base"}},
		{Hash: "head", Parents: []string{"base"}},
		{Hash: "base"},
	}
	graph := historyGraphWithWorking(commits, "head", true)
	if len(graph) != 4 || !graph[0].Working || len(graph[0].Edges) != 1 {
		t.Fatal("未创建工作区图谱节点")
	}
	lane := graph[0].Edges[0].To
	if graph[1].Column == lane {
		t.Fatal("工作区错误连接到其他分支的最新提交")
	}
	for _, edge := range graph[1].Edges {
		if edge.From == lane {
			lane = edge.To
			break
		}
	}
	if graph[2].Column != lane {
		t.Fatal("工作区没有连接到当前 HEAD")
	}
	for _, head := range []string{"missing", ""} {
		graph = historyGraphWithWorking(commits, head, true)
		if len(graph[0].Edges) != 0 {
			t.Fatal("HEAD 不可见时画出了错误连线")
		}
	}
}

func TestNativeHistoryWorkingReadFailureAndStagedOnly(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "已暂存内容\n")
	nativeGit(t, path, "add", "hello.txt")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	if !app.staged || !strings.Contains(app.diff.Text, "已暂存内容") ||
		!tester.HasText("已暂存文件") || !tester.HasText("暂无未暂存文件") {
		t.Fatal("只有已暂存文件时选错分组")
	}
	nativeGit(t, path, "commit", "-m", "暂存完成")
	writeNativeFile(t, path, "temporary.txt", "临时内容\n")
	app.refresh()
	finish()
	if app.selectedFile != "temporary.txt" || app.staged {
		t.Fatal("旧文件离开工作区后没有选择剩余文件")
	}
	if err := os.Remove(filepath.Join(path, "temporary.txt")); err != nil {
		t.Fatal(err)
	}
	app.selectHistoryWorkingFile("temporary.txt", false)
	finish()
	if app.problem == "" || app.diff.Text != "" || !app.historyWorking {
		t.Fatal("读取失败仍显示旧差异或未提供错误反馈")
	}
	app.refresh()
	finish()
	if app.problem != "" || app.historyWorking || app.commitHash != app.repository.snapshot.Head {
		t.Fatal("刷新没有恢复已消失的工作区文件")
	}
}

func TestNativeHistoryWorkingStagingMatchesChanges(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "修改内容\n")
	writeNativeFile(t, path, "other.txt", "另一个文件\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	app.fileQuery, app.fileFilter = "隐藏所有文件", "untracked"
	tester := ui.NewTester(app.view, 1440, 900)
	for _, name := range []string{"hello.txt", "other.txt"} {
		if _, found := tester.AccessByRole(ui.RoleCheckBox, "选择 未暂存文件 "+name); !found {
			t.Fatal("历史工作区缺少与文件变更一致的勾选操作", name)
		}
	}
	if err := tester.Click("选择 未暂存文件 hello.txt"); err != nil {
		t.Fatal(err)
	}
	if nativeGit(t, path, "diff", "--cached", "--name-only") != "" {
		t.Fatal("勾选文件直接修改了暂存区")
	}
	if err := tester.Click("暂存所选文件"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if got := nativeGit(t, path, "diff", "--cached", "--name-only"); got != "hello.txt" {
		t.Fatal("批量暂存范围错误", got)
	}
	if !app.historyWorking || app.selectedFile != "hello.txt" || !app.staged ||
		app.fileQuery != "隐藏所有文件" || app.fileFilter != "untracked" {
		t.Fatal("暂存改变了历史工作区选择或文件变更筛选条件")
	}
	if err := tester.Click("选择 已暂存文件 hello.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("取消暂存所选文件"); err != nil {
		t.Fatal(err)
	}
	finish()
	if nativeGit(t, path, "diff", "--cached", "--name-only") != "" || app.staged {
		t.Fatal("取消暂存没有恢复未暂存文件选择")
	}
}

func TestNativeHistoryWorkingSharedFileViews(t *testing.T) {
	app, path, finish := nativeFixture(t)
	if err := os.MkdirAll(filepath.Join(path, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	writeNativeFile(t, path, "src/a.txt", "first\n")
	writeNativeFile(t, path, "src/z.txt", "last\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	app.prefs.FileSort, app.prefs.FileDescending = "name", true
	tester := ui.NewTester(app.view, 1440, 900)
	first, firstFound := tester.AccessByRole(ui.RoleButton, "src/a.txt")
	last, lastFound := tester.AccessByRole(ui.RoleButton, "src/z.txt")
	if !firstFound || !lastFound || last.Bounds.Y >= first.Bounds.Y {
		t.Fatal("历史工作区未沿用文件排序偏好")
	}
	app.prefs.FileTree = true
	tester.Frame()
	if _, found := tester.AccessByRole(ui.RoleTree, "未暂存文件目录树"); !found {
		t.Fatal("历史工作区未沿用目录树偏好")
	}
	if err := tester.Click("src/z.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if !app.historyWorking || app.selectedFile != "src/z.txt" || app.commitHash != "" ||
		!strings.Contains(app.diff.Text, "last") {
		t.Fatal("共享文件行未保留历史工作区选择和差异")
	}
	if err := tester.Click("选择 未暂存文件 src/z.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("暂存所选文件"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if got := nativeGit(t, path, "diff", "--cached", "--name-only"); got != "src/z.txt" ||
		!app.historyWorking || !app.staged || app.selectedFile != "src/z.txt" {
		t.Fatal("目录树批量暂存丢失文件选择", got)
	}
}

func TestNativeHistoryWorkingStaging(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "修改内容\n")
	writeNativeFile(t, path, "other.txt", "另一个文件\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	app.prefs.Drafts[app.repository.snapshot.Path] = "保留提交草稿"
	app.fileQuery, app.fileFilter = "隐藏所有文件", "tracked"
	app.historyQuery = "尚未执行的搜索"
	tester := ui.NewTester(app.view, 1440, 900)
	for _, action := range []string{"暂存文件", "取消暂存文件", "全部暂存", "全部取消暂存"} {
		if err := tester.Click(action); err != nil {
			t.Fatal(err)
		}
		finish()
		tester.Frame()
		staged := action == "暂存文件" || action == "全部暂存"
		if app.problem != "" || app.screen != "history" || !app.historyWorking || app.selectedFile != "hello.txt" ||
			app.staged != staged || !app.canApplyPatch() {
			t.Fatalf("%s 后未保留工作区与补丁: file=%s staged=%v problem=%s", action, app.selectedFile, app.staged, app.problem)
		}
		expected := ""
		if action == "暂存文件" {
			expected = "hello.txt"
		} else if action == "全部暂存" {
			expected = "hello.txt\nother.txt"
		}
		if got := nativeGit(t, path, "diff", "--cached", "--name-only"); got != expected {
			t.Fatalf("%s 暂存范围错误: %q", action, got)
		}
		if app.historyResult.query != "" || app.historyQuery != "尚未执行的搜索" ||
			app.prefs.Drafts[app.repository.snapshot.Path] != "保留提交草稿" {
			t.Fatal("暂存改变了历史筛选或提交草稿")
		}
	}
	app.selectCommit(app.history[0].Hash)
	finish()
	tester.Frame()
	for _, label := range []string{"暂存文件", "暂存此区块", "选择行"} {
		if _, found := tester.AccessByRole(ui.RoleButton, label); found {
			t.Fatal("已提交记录出现写操作", label)
		}
	}
	app.stageSelectedFile()
	app.applyHunk()
	if app.busy {
		t.Fatal("已提交记录执行了暂存")
	}
}

func TestNativeHistoryWorkingPatchActions(t *testing.T) {
	app, path, finish := nativeFixture(t)
	before := "old first\n" + strings.Repeat("context\n", 12) + "old last\n"
	after := strings.ReplaceAll(before, "old", "new")
	writeNativeFile(t, path, "hello.txt", before)
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "两个独立区块")
	writeNativeFile(t, path, "hello.txt", after)
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	tester := ui.NewTester(app.view, 1800, 900)
	if len(app.patch.Hunks) != 2 {
		t.Fatalf("历史工作区未加载完整区块: %+v", app.patch)
	}
	if err := tester.Click("暂存此区块"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if got := nativeGit(t, path, "show", ":hello.txt"); got != strings.TrimSpace(strings.Replace(before, "old first", "new first", 1)) {
		t.Fatal("区块暂存影响了另一个区块", got)
	}
	if app.staged || !app.canApplyPatch() || len(app.patch.Hunks) != 1 {
		t.Fatal("部分暂存后未保持未暂存区块选择")
	}
	if err := tester.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if err := tester.Click("取消此区块暂存"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.staged || !app.historyWorking || nativeGit(t, path, "diff", "--cached") != "" {
		t.Fatal("区块取消暂存后未跟随到未暂存分组")
	}
	for _, staged := range []bool{false, true} {
		if staged {
			app.selectHistoryWorkingFile("hello.txt", true)
			finish()
			tester.Frame()
		}
		if err := tester.Click("选择行"); err != nil {
			t.Fatal(err)
		}
		if err := tester.Click("+new first"); err != nil {
			t.Fatal(err)
		}
		if err := tester.Click("应用所选行"); err != nil {
			t.Fatal(err)
		}
		finish()
		tester.Frame()
		expected := strings.TrimSpace(before)
		if !staged {
			expected = strings.TrimSpace(strings.Replace(before, "old first\n", "old first\nnew first\n", 1))
		}
		if got := nativeGit(t, path, "show", ":hello.txt"); got != expected {
			t.Fatalf("逐行操作范围错误: staged=%v content=%q", staged, got)
		}
		if app.dialog != nil || !app.historyWorking || app.problem != "" || !app.canApplyPatch() {
			t.Fatalf("逐行操作后状态异常: %s", app.problem)
		}
	}
	if content, err := os.ReadFile(filepath.Join(path, "hello.txt")); err != nil || string(content) != after {
		t.Fatal("部分暂存操作改变了工作区", err)
	}
	app.refreshOnFocus()
	finish()
	if !app.canApplyPatch() || len(app.patch.Hunks) != 2 {
		t.Fatal("焦点刷新丢失可操作补丁")
	}
	writeNativeFile(t, path, "hello.txt", "外部修改\n")
	app.applyHunk()
	finish()
	if app.problem == "" || nativeGit(t, path, "diff", "--cached") != "" {
		t.Fatal("未拒绝过期区块或错误修改索引")
	}
}

func TestNativeHistoryWorkingWriteGuards(t *testing.T) {
	app, path, finish := nativeFixture(t)
	writeNativeFile(t, path, "hello.txt", "修改内容\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	app.selectedFiles["false:hello.txt"] = true
	for _, state := range []string{"readonly", "reading", "busy"} {
		app.writable = state != "readonly"
		app.busy = state == "busy"
		if state == "reading" {
			app.readTask = &nativeRead{kind: nativeReadDiff, cancel: func() {}}
		}
		tester := ui.NewTester(app.view, 1800, 900)
		for _, label := range []string{"暂存所选文件", "全部暂存", "暂存文件", "暂存此区块", "选择行"} {
			button, found := tester.AccessByRole(ui.RoleButton, label)
			if !found || !button.Disabled {
				t.Fatalf("%s 未禁用 %s: %+v", state, label, button)
			}
		}
		if app.canApplyPatch() {
			t.Fatal("不可写状态仍允许区块操作", state)
		}
		checkbox, found := tester.AccessByRole(ui.RoleCheckBox, "选择 未暂存文件 hello.txt")
		if !found || !checkbox.Disabled {
			t.Fatal("不可写状态未禁用文件勾选", state)
		}
		app.readTask, app.busy, app.writable = nil, false, true
	}
	// 快照文件视为不可变（界面缓存按切片标识失效），按刷新路径整体替换。
	files := slices.Clone(app.repository.snapshot.Files)
	files[0].Conflict = true
	app.repository.snapshot.Files = files
	app.selectedFile = ""
	tester := ui.NewTester(app.view, 1024, 680)
	if err := tester.Click("hello.txt"); err != nil {
		t.Fatal(err)
	}
	finish()
	tester.Frame()
	if app.conflict != nil || app.workingFileActions() || app.canApplyPatch() {
		t.Fatal("历史页意外开放冲突编辑")
	}
	for _, control := range []struct {
		role  ui.Role
		label string
	}{
		{ui.RoleCheckBox, "选择 未暂存文件 hello.txt"},
		{ui.RoleButton, "全部暂存"},
	} {
		button, found := tester.AccessByRole(control.role, control.label)
		if !found || !button.Disabled {
			t.Fatal("冲突文件仍可直接暂存", control.label)
		}
	}
}

func TestNativeHistoryWorkingCompactActions(t *testing.T) {
	app, path, finish := nativeFixture(t)
	name := strings.Repeat("long-file-name-", 8) + ".txt"
	writeNativeFile(t, path, name, "original\n")
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "长文件名")
	writeNativeFile(t, path, name, "staged\n")
	nativeGit(t, path, "add", ".")
	writeNativeFile(t, path, name, "working\n")
	app.refresh()
	finish()
	app.screen = "history"
	app.searchHistory(false)
	finish()
	app.selectHistoryWorking()
	finish()
	for _, appearance := range []string{appearanceLight, appearanceDark} {
		app.prefs.Appearance = appearance
		tester := ui.NewTester(app.view, 1024, 680)
		for _, control := range []struct {
			role  ui.Role
			label string
		}{
			{ui.RoleButton, "全部暂存"},
			{ui.RoleButton, "全部取消暂存"},
			{ui.RoleCheckBox, "选择 未暂存文件 " + name},
			{ui.RoleCheckBox, "选择 已暂存文件 " + name},
		} {
			button, found := tester.AccessByRole(control.role, control.label)
			if !found || button.Offscreen || button.Bounds.W <= 0 || button.Bounds.X+button.Bounds.W > 1024 ||
				button.Bounds.Y+button.Bounds.H > 680 {
				t.Fatalf("窄窗口操作不可见: %s %+v", control.label, button)
			}
		}
		if directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); directory != "" {
			saveNativeScreenshot(t, tester, directory, "native-history-working-compact-"+appearance+".png")
		}
		toolbar, found := tester.AccessByRole(ui.RoleToolbar, "差异操作")
		if !found {
			t.Fatal("缺少差异操作工具栏")
		}
		opened := false
		for _, node := range tester.AccessAll() {
			if node.Name == "更多" && !node.Offscreen &&
				node.Bounds.X >= toolbar.Bounds.X && node.Bounds.Y >= toolbar.Bounds.Y &&
				node.Bounds.X+node.Bounds.W <= toolbar.Bounds.X+toolbar.Bounds.W &&
				node.Bounds.Y+node.Bounds.H <= toolbar.Bounds.Y+toolbar.Bounds.H {
				tester.Press(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
				tester.Release(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
				opened = true
				break
			}
		}
		if !opened {
			t.Fatal("窄窗口缺少差异操作溢出菜单")
		}
		if err := tester.ChooseMenuItem("选择行"); err != nil {
			t.Fatal(err)
		}
		if app.dialog == nil || app.dialog.title != "选择变更行" {
			t.Fatal("无法通过溢出菜单打开逐行操作")
		}
		tester.Key(0, ui.KeyEscape)
		if app.dialog != nil {
			t.Fatal("逐行弹窗无法通过 Esc 关闭")
		}
	}
}
