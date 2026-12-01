// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
)

func TestNativeRemoteProgressStatusAndFailureDetails(t *testing.T) {
	app, _, finish := nativeFixture(t)
	tester := ui.NewTester(app.view, 900, 650)
	release := make(chan error, 1)
	operation := func(ctx context.Context, _ string) error {
		select {
		case err := <-release:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	app.runRemoteSync(nil, "push", locales.Pushing(), "origin/main", operation)
	app.remoteProgress.progress = gitrepo.RemoteProgress{Phase: gitrepo.RemoteSending, Percent: 68}
	tester.Frame()
	if _, found := tester.Find("68%"); !found {
		t.Fatal("status bar did not show upload progress")
	}
	if directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); directory != "" {
		saveNativeScreenshot(t, tester, directory, "remote-progress.png")
	}
	app.prefs.Appearance = appearanceDark
	app.remoteProgress.target += strings.Repeat("/long-branch", 8)
	tester.SetSize(780, 480)
	tester.Frame()
	if bounds, found := tester.Find("68%"); !found || bounds.X+bounds.W > 780 {
		t.Fatalf("progress is clipped in a compact dark window: %+v", bounds)
	}
	release <- errors.New("remote rejected update")
	finish()
	tester.Frame()
	if app.dialog != nil || app.problem != "remote rejected update" {
		t.Fatalf("failure should be visible without opening a dialog: %q", app.problem)
	}
	if err := tester.Click(locales.ShowDetails()); err != nil {
		t.Fatal(err)
	}
	if app.dialog == nil || app.dialog.errorDetails == nil {
		t.Fatal("could not open failure details")
	}
	app.closeDialog(app.dialog)
	app.runRemoteSync(nil, "pull", locales.Pulling(), "origin/main", operation)
	release <- nil
	finish() // 刷新阶段
	finish() // 操作结束
	tester.Frame()
	if _, found := tester.Find(locales.RemotePullComplete()); !found {
		t.Fatal("status bar did not show the completed pull")
	}
}

func TestNativePullProgressKeepsLoadedDiffInteractive(t *testing.T) {
	app, path, finish := nativeFixture(t)
	app.prefs.Appearance = appearanceLight
	app.prefs.DiffLayout = "unified"
	writeNativeFile(t, path, "hello.txt", "更新后的内容\n"+strings.Repeat("新增内容\n", 80))
	app.refresh()
	finish()
	app.selectFile("hello.txt", false)
	finish()
	tester := ui.NewTester(app.view, 1140, 660)

	release := make(chan struct{})
	target := "origin/main"
	app.runRemoteSync(nil, "pull", locales.Pulling(), target, func(ctx context.Context, _ string) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	app.remoteProgress.progress = gitrepo.RemoteProgress{Phase: gitrepo.RemoteReceiving, Percent: 68}
	tester.Frame()
	if bounds, found := tester.Find("68%"); !found || bounds.Y < 52 || bounds.Y+bounds.H > 92 {
		t.Errorf("拉取进度应在工具栏下方: %+v", bounds)
	}
	if _, found := tester.Find(locales.RemotePullingFrom(target)); !found {
		t.Error("拉取进度应显示目标分支")
	}
	for _, label := range []string{locales.Pull(), locales.Push(), locales.Branch(), locales.StageFile(), locales.BrowseFile()} {
		button, found := tester.AccessByRole(ui.RoleButton, label)
		if !found || !button.Disabled {
			t.Errorf("拉取期间应禁用 %q: %+v", label, button)
		}
	}
	layout, found := tester.AccessByRole(ui.RolePopUpButton, locales.DiffLayout())
	if !found || layout.Disabled {
		t.Fatalf("拉取期间应允许切换已加载 Diff 的布局: %+v", layout)
	}
	field, found := tester.AccessByRole(ui.RoleTextField, locales.DiffText())
	if !found || field.Disabled || !field.ReadOnly {
		t.Fatalf("拉取期间 Diff 正文应可选择且只读: %+v", field)
	}
	state := &app.unifiedDiffs[0].state
	y := field.Bounds.Y + float32(state.LineTop(0)-state.ScrollY()) + 8
	tester.Press(field.Bounds.X+2, y)
	tester.Move(field.Bounds.X+190, y)
	tester.Release(field.Bounds.X+190, y)
	tester.Key(ui.Cmd, ui.KeyC)
	if got := tester.Clipboard(); got != "原始内容" {
		t.Errorf("拉取时复制差异正文得到 %q", got)
	}
	tester.Scroll(field.Bounds.X+180, field.Bounds.Y+70, 0, 300)
	if state.ScrollY() <= 0 {
		t.Error("拉取期间无法滚动已加载的 Diff")
	}
	if err := tester.Click(locales.DiffLayout()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.SplitDiff()); err != nil {
		t.Fatal(err)
	}
	if app.prefs.DiffLayout != "split" {
		t.Fatal("拉取期间未切换到并排 Diff")
	}

	directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS")
	if directory != "" {
		saveNativeScreenshot(t, tester, directory, "pull-implementation-light.png")
	}
	app.prefs.Appearance = appearanceDark
	app.remoteProgress.target += strings.Repeat("/long-upstream-name", 12)
	tester.SetSize(780, 480)
	if bounds, found := tester.Find("68%"); !found || bounds.X+bounds.W > 780 {
		t.Errorf("紧凑窗口中的拉取百分比被裁切: %+v", bounds)
	}
	app.remoteProgress.progress = gitrepo.RemoteProgress{Phase: gitrepo.RemotePreparing, Percent: gitrepo.RemotePercentUnknown}
	tester.Frame()
	if progress, found := tester.AccessByRole(ui.RoleProgress, locales.RemotePreparingObjects()); !found || progress.Bounds.Y < 52 {
		t.Errorf("等待远端期间应在顶部显示有阶段名称的进度指示器: %+v", progress)
	}
	if _, found := tester.Find("68%"); found {
		t.Error("没有百分比时应隐藏之前的百分比")
	}
	if directory != "" {
		saveNativeScreenshot(t, tester, directory, "pull-implementation-dark-waiting.png")
	}

	close(release)
	finish() // 刷新阶段
	finish() // 操作结束
	tester.Frame()
	if _, found := tester.Find(locales.RemotePullComplete()); !found || app.prefs.DiffLayout != "split" {
		t.Fatal("拉取完成后应显示完成提示并保留所选的 Diff 布局")
	}
	if button, found := tester.AccessByRole(ui.RoleButton, locales.StageFile()); !found || button.Disabled {
		t.Errorf("拉取完成后应恢复暂存入口: %+v", button)
	}
}
