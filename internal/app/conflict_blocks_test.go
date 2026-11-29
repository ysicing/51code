// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestNativeResolveIndividualConflictBlocks(t *testing.T) {
	app, path, finish := nativeFixture(t)
	fixture := func(first, last string) string {
		return "header\n" + first + "\n" + strings.Repeat("unchanged\n", 15) + last + "\nfooter\n"
	}
	writeNativeFile(t, path, "hello.txt", fixture("base A", "base B"))
	writeNativeFile(t, path, ".gitattributes", "hello.txt conflict-marker-size=4\n")
	nativeGit(t, path, "add", ".")
	nativeGit(t, path, "commit", "-m", "base")
	nativeGit(t, path, "switch", "-c", "incoming")
	writeNativeFile(t, path, "hello.txt", fixture("incoming A", "incoming B"))
	nativeGit(t, path, "commit", "-am", "incoming")
	nativeGit(t, path, "switch", "main")
	writeNativeFile(t, path, "hello.txt", fixture("current A", "current B"))
	nativeGit(t, path, "commit", "-am", "current")
	nativeGit(t, path, "config", "merge.conflictStyle", "diff3")
	if err := exec.Command("git", "-C", path, "merge", "incoming").Run(); err == nil {
		t.Fatal("expected merge conflicts")
	}
	file := filepath.Join(path, "hello.txt")
	original, err := os.ReadFile(file)
	if err != nil || strings.Count(string(original), "<<<< HEAD\n") != 2 {
		t.Fatalf("expected two conflict blocks: %s, %v", original, err)
	}
	app.refresh()
	finish()
	app.selectFile("hello.txt", false)
	finish()
	tester := ui.NewTester(app.view, 1024, 680)
	for index := 1; index <= 2; index++ {
		if app.conflictBase[index].DiffBase != app.conflictBase[0].Buffer {
			t.Fatalf("版本 %d 未标出相对基础版本的变化", index)
		}
	}
	if spans := app.conflictEdit.LineBackgrounds; len(spans) != 3 ||
		spans[0].Color == spans[2].Color || spans[0].Last >= spans[1].First || spans[1].Last >= spans[2].First {
		t.Fatalf("diff3 块没有分别标识当前、基础和传入内容：%+v", spans)
	}
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	divider := func() ui.Rect {
		t.Helper()
		button, _ := tester.AccessByRole(ui.RoleButton, locales.AcceptCurrentBlock())
		for _, control := range tester.AccessAll() {
			bounds := control.Bounds
			if control.Role == ui.RoleSplitter && bounds.W > bounds.H &&
				bounds.X <= button.Bounds.X && button.Bounds.X < bounds.X+bounds.W {
				return bounds
			}
		}
		t.Fatal("缺少冲突预览与合并结果之间的分隔线")
		return ui.Rect{}
	}
	dragDivider := func(delta float32) {
		t.Helper()
		before := divider()
		buttonBefore, _ := tester.AccessByRole(ui.RoleButton, locales.AcceptCurrentBlock())
		x, y := before.X+before.W/2, before.Y+before.H/2
		tester.Press(x, y)
		tester.Move(x, y+delta)
		tester.Release(x, y+delta)
		tester.Frame()
		after := divider()
		buttonAfter, _ := tester.AccessByRole(ui.RoleButton, locales.AcceptCurrentBlock())
		if moved := after.Y - before.Y; moved < delta-1 || moved > delta+1 {
			t.Fatalf("分隔线移动量 = %.1f，期望 %.1f", moved, delta)
		}
		if moved := buttonAfter.Bounds.Y - buttonBefore.Bounds.Y; moved < delta-1 || moved > delta+1 {
			t.Fatalf("结果工具栏移动量 = %.1f，期望 %.1f", moved, delta)
		}
	}

	for _, appearance := range []struct {
		dark   bool
		height int
		file   string
	}{
		{false, 680, "conflict-blocks-light.png"},
		{true, 600, "conflict-blocks-dark.png"},
	} {
		tester.SetSize(1024, appearance.height)
		tester.SetDark(appearance.dark)
		for _, label := range []string{locales.PreviousHunk(), locales.NextHunk(), locales.AcceptCurrentBlock(), locales.AcceptIncomingBlock(),
			locales.UndoConflictBlockChoice(), locales.SaveAndStage()} {
			button, found := tester.AccessByRole(ui.RoleButton, label)
			if !found || button.Offscreen || button.Bounds.W == 0 || button.Bounds.X+button.Bounds.W > 1024 {
				t.Fatalf("missing or clipped conflict action %q: %+v", label, button)
			}
		}
		dragDivider(60)
		if directory := os.Getenv("XSOURCETREE_TEST_SCREENSHOTS"); directory != "" {
			saveNativeScreenshot(t, tester, directory, appearance.file)
		}
		dragDivider(-60)
	}
	beforeKey := divider()
	tester.Key(0, ui.KeyDown)
	if divider().Y <= beforeKey.Y {
		t.Fatal("分隔线获得焦点后，下方向键未扩大预览区")
	}

	click(locales.AcceptCurrentBlock())
	if chosen, ok := tester.AccessByRole(ui.RoleButton, locales.AcceptedCurrentBlock()); !ok || !chosen.Disabled {
		t.Fatal("选择当前版本后，工具栏没有显示已采用的来源")
	}
	click(locales.NextHunk())
	for index := range app.conflictBase {
		if line := app.conflictBase[index].CursorPos().Line; line != 17 {
			t.Fatalf("版本 %d 未定位到第二个冲突，行号 = %d", index, line)
		}
		spans := app.conflictBase[index].LineBackgrounds
		if len(spans) != 1 || spans[0].First != 17 || spans[0].Last != 17 {
			t.Fatalf("版本 %d 未标出第二个冲突片段：%+v", index, spans)
		}
	}
	if line := app.conflictEdit.CursorPos().Line; line != 17 {
		t.Fatalf("next block cursor line = %d", line)
	}
	click(locales.AcceptIncomingBlock())
	if chosen, ok := tester.AccessByRole(ui.RoleButton, locales.AcceptedIncomingBlock()); !ok || !chosen.Disabled {
		t.Fatal("选择传入版本后，工具栏没有显示已采用的来源")
	}
	click(locales.PreviousHunk())
	click(locales.UndoConflictBlockChoice())
	draft := app.conflictEdit.Buffer.String()
	if strings.Count(draft, "<<<< HEAD\n") != 1 || !strings.Contains(draft, "incoming B\nfooter") || !strings.Contains(draft, "|||| ") {
		t.Fatalf("undo must restore only the first diff3 block: %q", draft)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != string(original) ||
		nativeGit(t, path, "ls-files", "-u", "--", "hello.txt") == "" {
		t.Fatal("block controls must only modify the draft")
	}
	click(locales.SaveAndStage())
	finish()
	if app.dialog == nil || app.problem == "" || app.conflictEdit.Buffer.String() != draft ||
		nativeGit(t, path, "ls-files", "-u", "--", "hello.txt") == "" {
		t.Fatal("custom conflict markers must block staging and preserve the draft")
	}
	app.closeDialog(app.dialog)
	tester.Frame()
	click(locales.AcceptIncomingBlock())
	click(locales.SaveAndStage())
	finish()
	if got := nativeGit(t, path, "show", ":hello.txt"); got != strings.TrimSpace(fixture("incoming A", "incoming B")) {
		t.Fatalf("staged result = %q, problem = %s", got, app.problem)
	}
}

func TestConflictPreviewMatchesOnlyUniqueWholeLines(t *testing.T) {
	for _, test := range []struct {
		source, excerpt string
		offset          int
		match           bool
	}{
		{"prefix foo\nfoo\nfooter", "foo\n", 11, true},
		{"first\nlast", "last\n", 6, true},
		{"foo\nfoo\nfoo", "foo\nfoo\n", -1, false},
		{"foo\nbar", "fo\n", -1, false},
		{"foo\nbar", "", -1, false},
	} {
		offset, ok := uniqueConflictOffset(test.source, test.excerpt)
		if ok != test.match || ok && offset != test.offset {
			t.Errorf("uniqueConflictOffset(%q, %q) = %d, %v", test.source, test.excerpt, offset, ok)
		}
	}
}

func TestConflictBlockUndoPreservesManualEdits(t *testing.T) {
	const first = "<<<<<<< HEAD\n=======\nincoming A\n>>>>>>> topic\n"
	const second = "<<<<<<< HEAD\ncurrent B\n=======\nincoming B\n>>>>>>> topic\n"
	buffer := editor.NewBuffer("header\n" + first + second + "footer\n")
	var state nativeConflictBlocks
	state.sync(buffer, 7)
	state.choose(false)
	state.index = 1
	state.choose(true)
	buffer.Edit(editor.Edit{Start: 0, End: len("header"), Text: "edited header"})
	state.sync(buffer, 7)
	if len(state.blocks) != 2 || state.blocks[0].original == "" {
		t.Fatalf("an edit before the block lost its undo record: %+v", state.blocks)
	}
	state.index = 0
	state.undo()
	if got := buffer.String(); got != "edited header\n"+first+"incoming B\nfooter\n" {
		t.Fatalf("undo changed text outside the block: %q", got)
	}
	start := strings.Index(buffer.String(), "incoming B")
	buffer.Edit(editor.Edit{Start: start, End: start + len("incoming B"), Text: "manual B"})
	state.sync(buffer, 7)
	if len(state.blocks) != 1 || state.blocks[0].original != "" {
		t.Fatalf("undo must not replace a manually edited block: %+v", state.blocks)
	}
}

func TestConflictBlocksSkipAmbiguousMarkers(t *testing.T) {
	const nested = "<<<<<<< HEAD\n<<<<<<< other\none\n=======\ntwo\n>>>>>>> incoming\n=======\nthree\n>>>>>>> topic\n"
	const complete = "<<<<<<< HEAD\ncurrent\n=======\n>>>>>>> topic"
	buffer := editor.NewBuffer(nested + complete)
	var state nativeConflictBlocks
	state.sync(buffer, 7)
	if len(state.blocks) != 1 || state.blocks[0].start != len(nested) {
		t.Fatalf("expected only the unambiguous block: %+v", state.blocks)
	}
	state.choose(true)
	if got := buffer.String(); got != nested {
		t.Fatalf("empty choice at EOF should remove only its block: %q", got)
	}
	state.undo()
	if got := buffer.String(); got != nested+complete {
		t.Fatalf("undo should restore original markers at EOF: %q", got)
	}
}

func TestConflictBlockChoicesPreserveMixedLineEndings(t *testing.T) {
	const prefix = "header\r\n"
	const first = "<<<<<<< HEAD\none\r\n=======\ntwo\r\n>>>>>>> topic\n"
	const second = "<<<<<<< HEAD\r\ncurrent\r\n=======\r\nincoming\n>>>>>>> topic\r\n"
	const suffix = "footer"
	for _, test := range []struct {
		name     string
		incoming bool
		chosen   string
	}{
		{"current", false, "one\r\n"},
		{"incoming", true, "two\r\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var app nativeApp
			app.conflictEdit.Buffer = editor.NewBuffer(prefix + first + second + suffix)
			state := &app.conflictBlocks
			state.sync(app.conflictEdit.Buffer, 7)
			state.choose(test.incoming)
			if got := app.conflictDraft(); got != prefix+test.chosen+second+suffix {
				t.Fatalf("first choice = %q", got)
			}
			state.index = 1
			state.choose(true)
			state.index = 0
			state.undo()
			if got := app.conflictDraft(); got != prefix+first+"incoming\n"+suffix {
				t.Fatalf("undo changed the first block's endings or the second choice: %q", got)
			}
			state.index = 1
			state.undo()
			if got := app.conflictDraft(); got != prefix+first+second+suffix {
				t.Fatalf("undo did not restore the original bytes: %q", got)
			}
		})
	}
}
