// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/internal/workspace"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func focusRepositoryTagField(t *testing.T, tester *ui.Tester) {
	t.Helper()
	field, found := tester.AccessByRole(ui.RoleTextField, locales.NewRepositoryTag())
	if !found || field.Offscreen {
		t.Fatal("标签编辑框不可用")
	}
	bounds := field.Bounds
	tester.ClickAt(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
}

func TestNativeRepositoryTagEditorLayoutAndSaveState(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.showLibrary()
	entry := &app.library.Repositories[0]
	entry.Name = "billing"
	entry.Path = "/Users/dev/Work/" + strings.Repeat("workspace/", 8) + "services/billing"
	longTag := strings.Repeat("发布复核", 20)
	entry.Tags = []string{"生产", "支付", "合并请求已通过复核", longTag, "待发布"}
	tester := ui.NewTester(app.view, 720, 560)
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	button := func(label string) ui.AccessInfo {
		t.Helper()
		node, found := tester.AccessByRole(ui.RoleButton, label)
		if !found {
			t.Fatalf("找不到按钮 %q", label)
		}
		return node
	}
	checkSave := func(disabled bool) {
		t.Helper()
		if button(locales.Save()).Disabled != disabled {
			t.Fatalf("保存按钮禁用状态应为 %v", disabled)
		}
	}
	click(locales.Manage() + " " + entry.Name)
	if err := tester.ChooseMenuItem(locales.EditRepositoryTags()); err != nil {
		t.Fatal(err)
	}
	checkSave(true)
	name, nameFound := tester.AccessByRole(ui.RoleText, entry.Name)
	path, pathFound := tester.AccessByRole(ui.RoleText, entry.Path)
	field, fieldFound := tester.AccessByRole(ui.RoleTextField, locales.NewRepositoryTag())
	if !nameFound || !pathFound || !fieldFound || path.Description != entry.Path ||
		name.Bounds.Y >= path.Bounds.Y || path.Bounds.H >= 22 || path.Bounds.Y+path.Bounds.H > field.Bounds.Y {
		t.Fatalf("仓库名和单行路径应依次显示于输入框上方: %v / %v / %v", name.Bounds, path.Bounds, field.Bounds)
	}
	first := button(locales.RemoveRepositoryTag("生产")).Bounds
	second := button(locales.RemoveRepositoryTag("支付")).Bounds
	wrapped := button(locales.RemoveRepositoryTag(longTag))
	label, found := tester.AccessByRole(ui.RoleText, "生产")
	if !found || first.X-label.Bounds.X-label.Bounds.W > 12 || first.Y != second.Y || second.X <= first.X ||
		wrapped.Offscreen || wrapped.Bounds.Y <= first.Y || wrapped.Bounds.X+wrapped.Bounds.W > field.Bounds.X+path.Bounds.W {
		t.Fatalf("标签应相邻排列、换行且保留可见的移除按钮: %v / %v / %v", first, second, wrapped.Bounds)
	}
	if directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); directory != "" {
		saveNativeScreenshot(t, tester, directory, "repository-tag-editor-compact-light.png")
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, directory, "repository-tag-editor-compact-dark.png")
	}

	focusRepositoryTagField(t, tester)
	tester.Type("生产")
	checkSave(true)
	if !button(locales.Add()).Disabled {
		t.Fatal("重复标签不应启用添加")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)
	click(locales.RemoveRepositoryTag("待发布"))
	checkSave(false)
	focusRepositoryTagField(t, tester)
	tester.Type("待发布")
	checkSave(true)
	tester.Key(0, ui.KeyEnter)
	checkSave(true)
	tester.Type("新项目")
	checkSave(false)
	tester.Key(0, ui.KeyEnter)
	click(locales.RemoveRepositoryTag("新项目"))
	checkSave(true)
}

func TestNativeLibraryRepositoryTags(t *testing.T) {
	app, _, finish := nativeFixture(t)
	app.showLibrary()
	local := app.library.Repositories[0]
	remote := gitrepo.SSHWorkspace{Host: "staging", Path: "/srv/api"}
	library, err := app.service.manager.OpenSSH(t.Context(), remote, remote, "")
	if err != nil {
		t.Fatal(err)
	}
	app.library = library
	tester := ui.NewTester(app.view, 880, 600)
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(entry string) {
		t.Helper()
		click(locales.Manage() + " " + entry)
		if err := tester.ChooseMenuItem(locales.EditRepositoryTags()); err != nil {
			t.Fatal(err)
		}
		focusRepositoryTagField(t, tester)
	}
	add := func(tag string) {
		t.Helper()
		tester.Type(tag)
		tester.Key(0, ui.KeyEnter)
		if app.dialog == nil || app.busy || !tester.HasText(tag) {
			t.Fatalf("回车没有将 %q 添加到标签草稿", tag)
		}
	}
	save := func() {
		t.Helper()
		click(locales.Save())
		finish()
		tester.Frame()
	}

	click(locales.Ungrouped())
	edit(local.Name)
	add("支付")
	add("生产")
	add("生产")
	save()
	edit("staging:/srv/api")
	add("远端 API")
	tester.Type("生产")
	save()
	if !tester.HasText("支付") || !tester.HasText("远端 API") ||
		!slices.Equal(app.library.Repositories[0].Tags, []string{"支付", "生产"}) ||
		!slices.Equal(app.library.SSHRepositories[0].Tags, []string{"远端 API", "生产"}) {
		t.Fatal("混合仓库列表未保存或显示多个标签")
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "repository-tags.png")
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, dir, "repository-tags-dark.png")
	}
	nodes := tester.AccessAll()
	search := slices.IndexFunc(nodes, func(node ui.AccessInfo) bool {
		return node.Placeholder == locales.SearchRepositories() && !node.Offscreen
	})
	if search < 0 {
		t.Fatal("混合仓库列表未显示搜索框")
	}
	bounds := nodes[search].Bounds
	tester.ClickAt(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	tester.Type("支付 生产")
	if !tester.HasText(local.Path) || tester.HasText("staging:/srv/api") {
		t.Fatal("混合仓库列表未同时匹配两个标签")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type(local.Name + " 支付")
	if !tester.HasText(local.Path) || tester.HasText("staging:/srv/api") {
		t.Fatal("混合仓库列表未组合匹配本地仓库名和标签")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("api 生产 远端")
	if tester.HasText(local.Path) || !tester.HasText("staging:/srv/api") {
		t.Fatal("混合仓库列表未组合匹配 SSH 仓库名和标签")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)

	click(locales.RemoteRepositories())
	click(locales.SearchSshRepositories())
	tester.Type("STAGING:/srv/api 远端 生产")
	if !tester.HasText("staging:/srv/api") {
		t.Fatal("远程仓库列表未组合匹配 SSH 地址和标签")
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(0, ui.KeyBackspace)
	edit("staging:/srv/api")
	click(locales.RemoveRepositoryTag("远端 API"))
	click(locales.Cancel())
	click(locales.DiscardEdits())
	if !tester.HasText("远端 API") || !slices.Equal(app.library.SSHRepositories[0].Tags, []string{"远端 API", "生产"}) {
		t.Fatal("取消编辑改变了已保存的标签")
	}
	edit("staging:/srv/api")
	click(locales.RemoveRepositoryTag("远端 API"))
	save()
	if tester.HasText("远端 API") || !slices.Equal(app.library.SSHRepositories[0].Tags, []string{"生产"}) {
		t.Fatal("移除单个标签后远端列表状态不正确")
	}
	click(locales.LocalRepositories())
	if !tester.HasText("支付") {
		t.Fatal("本地列表未显示标签")
	}

	tester.SetSize(720, 560)
	edit(local.Name)
	draft := strings.Repeat("较长的仓库标签", 20)
	tester.Type(draft)
	if _, err := app.service.manager.Remove(local.Path); err != nil {
		t.Fatal(err)
	}
	save()
	if app.dialog == nil || app.dialog.errorDetails == nil {
		t.Fatal("保存失败后未显示错误")
	}
	click(locales.Close())
	input, found := tester.AccessByRole(ui.RoleTextField, locales.NewRepositoryTag())
	if app.dialog == nil || !found || input.Value != draft || !tester.HasText("支付") {
		t.Fatal("保存失败后未保留输入与原列表")
	}
}

func TestNativeRepositoryTagOverflow(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.showLibrary()
	entry := &app.library.Repositories[0]
	entry.Name = "billing"
	longTag := strings.Repeat("发布", 12)
	entry.Tags = []string{"支付", "生产", longTag}
	tester := ui.NewTester(app.view, 1050, 560)
	if !tester.HasText(longTag) || tester.HasText("+1") {
		t.Fatal("宽窗口没有显示所有标签")
	}
	tester.SetSize(720, 560)
	if !tester.HasText("billing") || !tester.HasText("支付") || tester.HasText(longTag) || !tester.HasText("+1") {
		t.Fatal("窄窗口没有在仓库名后折叠长标签")
	}
	if dir := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); dir != "" {
		saveNativeScreenshot(t, tester, dir, "repository-tags-compact.png")
		tester.SetDark(true)
		saveNativeScreenshot(t, tester, dir, "repository-tags-compact-dark.png")
	}
	tester.SetSize(1050, 560)
	if !tester.HasText(longTag) || tester.HasText("+1") {
		t.Fatal("恢复宽度后没有展开标签")
	}
}

func TestNativeRepositoryTagDraftClose(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.showLibrary()
	tester := ui.NewTester(app.view, 880, 600)
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click(locales.Manage() + " " + app.library.Repositories[0].Name)
	if err := tester.ChooseMenuItem(locales.EditRepositoryTags()); err != nil {
		t.Fatal(err)
	}
	editor := app.dialog
	focusRepositoryTagField(t, tester)
	tester.Type("保留标签草稿")
	tester.Key(0, ui.KeyEnter)
	if !tester.HasText("保留标签草稿") {
		t.Fatal("输入没有写入标签草稿")
	}
	for _, dismiss := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"Escape", func(*testing.T) { tester.Key(0, ui.KeyEscape) }},
		{"outside", func(*testing.T) { tester.ClickAt(10, 10) }},
		{"close icon", func(t *testing.T) {
			if err := tester.Click(locales.Close()); err != nil {
				t.Fatal(err)
			}
		}},
		{"cancel button", func(t *testing.T) {
			if err := tester.Click(locales.Cancel()); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		if !t.Run(dismiss.name, func(t *testing.T) {
			dismiss.run(t)
			if app.dialog == nil || app.dialog.parent != editor || !tester.HasText(locales.DiscardUnsavedTitle()) {
				t.Fatal("关闭编辑器未确认放弃")
			}
			if err := tester.Click(locales.Cancel()); err != nil {
				t.Fatal(err)
			}
			if app.dialog != editor || !tester.HasText("保留标签草稿") {
				t.Fatal("取消关闭后未保留草稿")
			}
		}) {
			return
		}
	}
	var prompts int
	app.closeMessage = func(options mygo.MessageOptions) (mygo.MessageResult, error) {
		prompts++
		if options.Message != locales.DiscardUnsavedTitle() || options.Detail == "" {
			t.Fatalf("窗口关闭确认内容错误: %+v", options)
		}
		return mygo.MessageResult{Button: 0}, nil
	}
	if app.prepareClose() || prompts != 1 || app.dialog != editor || !tester.HasText("保留标签草稿") {
		t.Fatal("取消关闭窗口后未保留草稿")
	}
	tester.Key(0, ui.KeyEscape)
	click(locales.DiscardEdits())
	if app.dialog != nil || len(app.service.Library().Repositories[0].Tags) != 0 {
		t.Fatal("确认放弃后草稿未关闭或误保存")
	}
}

func TestNativeLibraryUngroupedAndDefaultGroup(t *testing.T) {
	app, _, finish := nativeFixture(t)
	original := app.repository.snapshot.Path
	app.showLibrary()
	tester := ui.NewTester(app.view, 1024, 680)
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	choose := func(label string) {
		t.Helper()
		if err := tester.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
		finish()
		tester.Frame()
	}
	click(locales.Ungrouped())
	if app.group != ungroupedLibraryView || app.libraryEmpty() {
		t.Fatal("ungrouped repositories were not shown before any custom groups existed")
	}
	var err error
	app.library, err = app.service.CreateGroup("日常开发")
	if err != nil {
		t.Fatal(err)
	}
	group := app.library.Groups[0]
	tester.Frame()
	click(locales.ManageGroup(group.Name))
	choose(locales.DefaultAddToGroup())
	if app.library.DefaultGroupID != group.ID || !tester.HasText(locales.DefaultGroupBadge()) {
		t.Fatal("default group or its sidebar marker is missing")
	}
	app.scanResult = &workspace.ScanResult{}
	app.scanDialog()
	if app.dialog.choice != locales.Ungrouped() {
		t.Fatal("an explicit ungrouped view must take precedence over the default")
	}
	app.dialog = nil
	tester.Frame()
	click(locales.LocalRepositories())
	app.scanDialog()
	if app.dialog.choice != group.Name {
		t.Fatal("scan results from the overview did not preselect the default group")
	}
	app.dialog = nil
	tester.Frame()

	parent := t.TempDir()
	added := filepath.Join(parent, "desktop-app")
	nativeGit(t, parent, "init", "-b", "main", added)
	added, err = filepath.EvalSymlinks(added)
	if err != nil {
		t.Fatal(err)
	}
	click(locales.EnterPath())
	click(locales.FullRepositoryPath())
	tester.Type(added)
	click(locales.Add())
	finish()
	tester.Frame()
	if !slices.ContainsFunc(app.library.Repositories, func(entry workspace.LocalRepository) bool {
		return entry.Path == added && entry.GroupID == group.ID
	}) || !slices.ContainsFunc(app.library.Repositories, func(entry workspace.LocalRepository) bool {
		return entry.Path == original && entry.GroupID == ""
	}) {
		t.Fatal("the default did not apply exclusively to the newly added repository")
	}
	click(locales.Ungrouped())
	if _, found := tester.AccessByRole(ui.RoleButton, filepath.Base(added)); found {
		t.Fatal("the ungrouped view showed a grouped repository")
	}
	click(group.Name)
	if _, found := tester.AccessByRole(ui.RoleButton, filepath.Base(added)); !found {
		t.Fatal("the newly added repository is missing from its group")
	}
	if output := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); output != "" {
		for _, appearance := range []string{appearanceLight, appearanceDark} {
			app.prefs.Appearance = appearance
			tester.Frame()
			saveNativeScreenshot(t, tester, output, "native-library-default-group-"+appearance+".png")
		}
	}
	click(locales.ManageGroup(group.Name))
	choose(locales.DefaultAddToGroup())
	if app.library.DefaultGroupID != "" || tester.HasText(locales.DefaultGroupBadge()) {
		t.Fatal("clearing the default group did not remove its sidebar marker")
	}
	click(locales.ManageGroup(group.Name))
	choose(locales.DefaultAddToGroup())
	click(locales.ManageGroup(group.Name))
	if err := tester.ChooseMenuItem(locales.RemoveGroupMenu()); err != nil {
		t.Fatal(err)
	}
	click(locales.Remove())
	finish()
	tester.Frame()
	if app.group != ungroupedLibraryView || app.library.DefaultGroupID != "" {
		t.Fatal("removing the selected default group did not return to Ungrouped and clear the default")
	}
	if _, found := tester.AccessByRole(ui.RoleButton, filepath.Base(added)); !found {
		t.Fatal("the removed group's repository is missing from Ungrouped")
	}
}

func TestNativeLibraryOrganizationSortPersistsAndKeepsFilters(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.showLibrary()
	app.library = workspace.Library{
		Groups: []workspace.Group{{ID: "work", Name: "工作"}},
		Repositories: []workspace.LocalRepository{
			{Name: "旧仓库", Path: "/legacy", GroupID: "work"},
			{Name: "新仓库", Path: "/newest", GroupID: "work", LastOpenedAt: 200},
			{Name: "其他分组", Path: "/other", GroupID: "other", LastOpenedAt: 300},
		},
	}
	app.group = "work"
	tester := ui.NewTester(app.view, 960, 640)
	legacy, legacyFound := tester.AccessByRole(ui.RoleButton, "旧仓库")
	newest, newestFound := tester.AccessByRole(ui.RoleButton, "新仓库")
	if !legacyFound || !newestFound || legacy.Bounds.Y >= newest.Bounds.Y {
		t.Fatal("default sort changed legacy order")
	}
	if err := tester.Click(locales.RepositoryOrder()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tester.Menu(), []string{locales.RepositoryOrderDefault(), locales.RepositoryOrderRecent()}) {
		t.Fatal("sort did not use a compact menu", tester.Menu())
	}
	if err := tester.ChooseMenuItem(locales.RepositoryOrderRecent()); err != nil {
		t.Fatal(err)
	}
	legacy, _ = tester.AccessByRole(ui.RoleButton, "旧仓库")
	newest, _ = tester.AccessByRole(ui.RoleButton, "新仓库")
	if newest.Bounds.Y >= legacy.Bounds.Y || app.prefs.LibraryOrder != "recent" || app.group != "work" {
		t.Fatal("recent sort lost group filter or failed to reorder")
	}
	if _, found := tester.AccessByRole(ui.RoleButton, "其他分组"); found {
		t.Fatal("sort ignored the current group")
	}
	restored := newNativeApp(app.service, app.stateFile)
	t.Cleanup(restored.cancel)
	if restored.prefs.LibraryOrder != "recent" {
		t.Fatal("sort choice was not persisted")
	}
	app.query = "/legacy"
	tester.Frame()
	if _, found := tester.AccessByRole(ui.RoleButton, "新仓库"); found {
		t.Fatal("sort ignored repository search")
	}
	if app.library.Repositories[0].Path != "/legacy" {
		t.Fatal("sort rewrote the stored insertion order")
	}
}

func TestNativeLibraryOrganizationSortFailureAndCompactLayout(t *testing.T) {
	app, _, _ := nativeFixture(t)
	app.showLibrary()
	for _, appearance := range []string{appearanceLight, appearanceDark} {
		app.prefs.Appearance = appearance
		app.library.Repositories[0].Name = strings.Repeat("长仓库名称", 12)
		tester := ui.NewTester(app.view, 800, 600)
		button, found := tester.AccessByRole(ui.RoleMenuButton, locales.RepositoryOrder())
		if !found || button.Offscreen || button.Bounds.X+button.Bounds.W > 800 {
			t.Fatal("sort menu is clipped in compact library")
		}
		app.busy = true
		tester.Frame()
		button, _ = tester.AccessByRole(ui.RoleMenuButton, locales.RepositoryOrder())
		if !button.Disabled {
			t.Fatal("sort menu remained enabled during a task")
		}
		app.busy = false
	}
	app.stateFile = t.TempDir()
	tester := ui.NewTester(app.view, 960, 640)
	if err := tester.Click(locales.RepositoryOrder()); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem(locales.RepositoryOrderRecent()); err != nil {
		t.Fatal(err)
	}
	if app.prefs.LibraryOrder != "" || app.problem == "" {
		t.Fatal("failed sort preference save was not rolled back")
	}
}

func TestNativeLibraryOrganizationPreferenceMappingProtectsDestination(t *testing.T) {
	enabled := true
	original := nativePreferences{
		LastRepository: "/old",
		Drafts:         map[string]string{"/old": "保留草稿", "/other": "其他草稿"},
		RepositoryGit:  map[string]nativeGitOverride{"/old": {LFS: &enabled}},
		RepositoryAI:   map[string]nativeAIOverride{"/old": {Language: "zh"}},
	}
	next, err := relocatedLibraryPreferences(original, "/old", "/new")
	if err != nil || next.LastRepository != "/new" || next.Drafts["/new"] != "保留草稿" ||
		next.RepositoryGit["/new"].LFS != &enabled || next.RepositoryAI["/new"].Language != "zh" {
		t.Fatalf("path preferences not mapped: %+v %v", next, err)
	}
	if original.Drafts["/old"] != "保留草稿" || original.RepositoryGit["/old"].LFS != &enabled ||
		original.RepositoryAI["/old"].Language != "zh" {
		t.Fatal("preparing relocation mutated shared preferences")
	}
	for _, kind := range []string{"draft", "git", "ai"} {
		t.Run(kind, func(t *testing.T) {
			collision := original
			switch kind {
			case "draft":
				collision.Drafts = map[string]string{"/old": "旧草稿", "/new": "目标草稿"}
			case "git":
				collision.RepositoryGit = map[string]nativeGitOverride{"/old": {}, "/new": {}}
			case "ai":
				collision.RepositoryAI = map[string]nativeAIOverride{"/old": {}, "/new": {}}
			}
			got, err := relocatedLibraryPreferences(collision, "/old", "/new")
			if err == nil || !reflect.DeepEqual(got, collision) {
				t.Fatal("destination preferences were overwritten")
			}
		})
	}
}

func nativeRelocationFixture(t *testing.T) (*nativeApp, workspace.LocalRepository, string, func()) {
	t.Helper()
	app, _, finish := nativeFixture(t)
	app.showLibrary()
	path := app.library.Repositories[0].Path
	library, err := app.service.CreateGroup("工作")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.service.MoveRepository(path, library.Groups[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.service.MarkRepositoryOpened(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "relocated")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	app.library, err = app.service.RefreshLibrary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := app.library.Repositories[0]
	app.prefs.Drafts[path] = "保留草稿"
	app.prefs.RepositoryAI[path] = nativeAIOverride{Language: "zh"}
	app.prefs.LastRepository = path
	return app, entry, target, finish
}

func TestNativeLibraryOrganizationRelocatePickerPreservesGroupAndPreferences(t *testing.T) {
	app, entry, target, finish := nativeRelocationFixture(t)
	app.openDialog = func(options mygo.OpenDialogOptions) ([]string, error) {
		if !app.busy || !options.Directory || options.Multiple || options.Title != locales.RelocateRepository() {
			t.Fatal("relocation did not follow the directory picker convention", options)
		}
		return []string{target}, nil
	}
	tester := ui.NewTester(app.view, 960, 640)
	if err := tester.Click(locales.Manage() + " " + entry.Name); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem(locales.RelocateRepositoryMenu()); err != nil {
		t.Fatal(err)
	}
	finish()
	if !app.busy {
		t.Fatal("canonical path validation did not schedule relocation")
	}
	finish()
	tester.Frame()
	current := app.library.Repositories[0]
	if current.Path != target || current.GroupID != entry.GroupID || current.LastOpenedAt != entry.LastOpenedAt ||
		current.Problem != "" || app.problem != "" || app.prefs.LastRepository != target ||
		app.prefs.Drafts[target] != "保留草稿" || app.prefs.RepositoryAI[target].Language != "zh" {
		t.Fatalf("relocation lost data: %+v, %s", current, app.problem)
	}
	if _, exists := app.prefs.Drafts[entry.Path]; exists {
		t.Fatal("old path draft was not migrated")
	}
	restored := newNativeApp(app.service, app.stateFile)
	t.Cleanup(restored.cancel)
	if restored.prefs.Drafts[target] != "保留草稿" || restored.prefs.LastRepository != target {
		t.Fatal("relocated preferences did not persist")
	}
}

func TestNativeLibraryOrganizationRelocateCancelAndFailuresKeepEntry(t *testing.T) {
	for _, kind := range []string{"cancel", "picker", "invalid", "preferences", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			app, entry, target, finish := nativeRelocationFixture(t)
			switch kind {
			case "invalid":
				target = t.TempDir()
			case "preferences":
				app.stateFile = t.TempDir()
			case "duplicate":
				if _, err := app.service.AddRepositories(context.Background(), []string{target}, ""); err != nil {
					t.Fatal(err)
				}
				app.library = app.service.Library()
			}
			before := app.service.Library()
			app.openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
				switch kind {
				case "cancel":
					return nil, nil
				case "picker":
					return nil, errors.New("picker failure")
				default:
					return []string{target}, nil
				}
			}
			app.chooseRelocateRepository(entry)
			if kind == "invalid" || kind == "duplicate" {
				finish()
			}
			if kind == "duplicate" {
				app.prefs.Drafts["/unrelated"] = "并行草稿"
				app.prefs.LibraryOrder = "recent"
				finish()
				if app.prefs.Drafts["/unrelated"] != "并行草稿" || app.prefs.LibraryOrder != "recent" {
					t.Fatal("rollback overwrote unrelated shared preferences")
				}
			}
			if !reflect.DeepEqual(before, app.service.Library()) || app.prefs.Drafts[entry.Path] != "保留草稿" ||
				app.prefs.LastRepository != entry.Path || app.busy {
				t.Fatal("failed or cancelled relocation changed the entry or preferences")
			}
			if _, exists := app.prefs.Drafts[target]; exists {
				t.Fatal("failed relocation left mapped preferences")
			}
			if kind != "cancel" && app.problem == "" {
				t.Fatal("relocation failure was not reported")
			}
		})
	}
}

func TestNativeLibraryOrganizationRelocateReservesPathsAndBlocksOpenWindows(t *testing.T) {
	app, entry, target, finish := nativeRelocationFixture(t)
	desktop := &nativeDesktop{
		service: app.service, prefs: app.prefs, applied: *app.prefs, library: app,
		repositories: map[string]*nativeApp{}, opening: map[string]*nativeRepositoryOpening{},
	}
	app.desktop = desktop
	app.repository = nil
	desktop.repositories[entry.Path] = &nativeApp{}
	picked := false
	app.openDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		picked = true
		return []string{target}, nil
	}
	app.chooseRelocateRepository(entry)
	if picked || app.busy || app.problem != locales.RepositoryRelocationOpen() {
		t.Fatal("relocation of an open repository was allowed")
	}
	delete(desktop.repositories, entry.Path)
	pending := make(chan struct{})
	desktop.opening[entry.Path] = &nativeRepositoryOpening{source: app, done: pending}
	if !app.libraryRelocationBlocked(entry.Path) {
		t.Fatal("pending open request did not block relocation")
	}
	close(pending)
	delete(desktop.opening, entry.Path)
	app.relocateLibraryRepository(entry, target)
	if !app.busy || desktop.opening[entry.Path] == nil ||
		desktop.opening[entry.Path] != desktop.opening[target] ||
		!app.libraryRelocationBlocked(entry.Path, target) {
		t.Fatal("relocation did not reserve both paths against concurrent opens")
	}
	finish()
	if app.problem != "" || len(desktop.opening) != 0 || app.library.Repositories[0].Path != target {
		t.Fatalf("relocation did not release reservations: %+v %s", desktop.opening, app.problem)
	}
}
