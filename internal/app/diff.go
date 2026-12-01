// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"path/filepath"
	"strings"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/richtext"
)

type nativeFileViewer struct {
	full    bool
	preview bool
	side    int
	sources [2]*gitrepo.FileContent
	states  [2]editor.State
	// built 标记 states[i] 是否已按 sources[i] 构建。全文视图首次显示某个版本时才建 Buffer
	// （含语法识别），只看差异时不再为两个版本各建一份；版本内容变化时由 setSources 清除。
	built             [2]bool
	contextChanged    bool
	generatedExpanded bool
}

func (app *nativeApp) canApplyPatch() bool {
	return app.workingFileActions() && app.writable && !app.busy && app.readTask == nil &&
		app.patch.Supported && !app.fileViewer.contextChanged
}

func (app *nativeApp) workingFileActions() bool {
	if app.repository == nil || app.selectedFile == "" ||
		!(app.screen == "changes" || app.screen == "history" && app.historyWorking) {
		return false
	}
	for _, file := range app.repository.snapshot.Files {
		if file.Path == app.selectedFile {
			return !file.Conflict
		}
	}
	return false
}

func (viewer *nativeFileViewer) setSources(diff gitrepo.Diff) {
	sources := [2]*gitrepo.FileContent{diff.Old, diff.New}
	sameFile := viewer.sources[1] != nil && diff.New != nil &&
		viewer.sources[1].Path == diff.New.Path && viewer.sources[1].Revision == diff.New.Revision
	for index, source := range sources {
		previous := viewer.sources[index]
		if source != nil && previous != nil && source.SamePreview(*previous) {
			if *source == *previous {
				sources[index] = previous
			}
			continue
		}
		viewer.states[index], viewer.built[index] = editor.State{}, false
	}
	viewer.sources = sources
	if !sameFile {
		viewer.generatedExpanded = false
		viewer.side = 1
		if diff.New != nil && !diff.New.Present && diff.Old != nil && diff.Old.Present {
			viewer.side = 0
		}
	}
	viewer.contextChanged = false
}

// state 返回某个版本的全文编辑器状态，首次访问时构建。内容相同的版本保留原状态（含查找与滚动）。
func (viewer *nativeFileViewer) state(index int) *editor.State {
	if !viewer.built[index] {
		viewer.built[index] = true
		source := viewer.sources[index]
		if source != nil && source.Present && !source.Binary && !source.Truncated && !source.Unsupported {
			buffer := editor.NewBuffer(source.Text)
			buffer.SetLanguage(editor.LanguageForText(source.Path, source.Text))
			viewer.states[index] = editor.State{
				Buffer: buffer, ReadOnly: true, Label: locales.FileContentLabel(), NoScrollPastEnd: true,
			}
		}
	}
	return &viewer.states[index]
}

func fileVersionLabel(source *gitrepo.FileContent) string {
	if source == nil {
		return ""
	}
	switch source.Revision {
	case "WORKTREE":
		return locales.WorkingVersion()
	case "INDEX":
		return locales.IndexVersion()
	case "HEAD":
		return "HEAD"
	case "":
		return locales.AbsentVersion()
	default:
		return locales.CommitVersion(shortHash(source.Revision))
	}
}

func (app *nativeApp) fileVersionMenu(menu *ui.Menu) {
	for index, source := range app.fileViewer.sources {
		if source != nil && menu.Item(fileVersionLabel(source)).Radio(app.fileViewer.side == index).Chosen() {
			app.fileViewer.side = index
		}
	}
}

func (app *nativeApp) diffLayoutControl(c *ui.Context) {
	layouts := []struct{ value, label string }{
		{"auto", locales.AutomaticDiff()}, {"unified", locales.UnifiedDiff()}, {"split", locales.SplitDiff()},
	}
	labels := []string{layouts[0].label, layouts[1].label, layouts[2].label}
	selected := app.diffLayoutLabel()
	ui.Select(c, &selected, labels).Label(locales.DiffLayout()).Disabled(len(app.diffViews) == 0 && app.conflictPreview == nil).Width(92).MinWidth(72).Shrink(0).OnChange(func() {
		for _, layout := range layouts {
			if selected == layout.label {
				app.prefs.DiffLayout = layout.value
				app.prefs.Split = layout.value == "split"
				app.saveSettings()
			}
		}
	})
}

func (app *nativeApp) diffLayoutLabel() string {
	switch app.prefs.DiffLayout {
	case "split":
		return locales.SplitDiff()
	case "unified":
		return locales.UnifiedDiff()
	default:
		return locales.AutomaticDiff()
	}
}

func (app *nativeApp) fileHistoryAction() {
	file := app.selectedFile
	if (app.screen == "history" || app.screen == "search") && !app.historyWorking {
		file = app.commitFile
	} else if app.screen == "compare" && app.comparison != nil {
		file = app.comparison.file
	}
	if app.fileViewer.full {
		if source := app.fileViewer.sources[app.fileViewer.side]; source != nil {
			file = source.Path
		}
	}
	if app.ssh != nil {
		revision := "WORKTREE"
		if source := app.fileViewer.sources[app.fileViewer.side]; source != nil && source.Revision != "" {
			revision = source.Revision
		}
		app.startSSHHistory(revision, file)
		return
	}
	app.switchWorkspace("search")
	app.historyFile, app.historyQuery, app.historyFilter = file, "", gitrepo.HistoryFilter{}
	app.searchDateEnabled = false
	app.executeSearch()
}

func (app *nativeApp) diffBrowserContext() (*gitrepo.FileContent, editor.Pos) {
	side, position := app.fileViewer.side, editor.Pos{}
	if app.fileViewer.full {
		if state := &app.fileViewer.states[side]; state.Buffer != nil {
			position = state.CursorPos()
		}
	} else if len(app.diffViews) == 1 && !app.fileViewer.contextChanged {
		diff := app.diffViews[0]
		if diff.Layout == editor.DiffSplit {
			side, position = 1, diff.CursorPos()
			if diff.ActiveSide() == editor.DiffOld {
				side = 0
			}
		} else if len(app.unifiedDiffs) == 1 {
			unified := &app.unifiedDiffs[0]
			if unified.state.Buffer != nil {
				cursor := unified.state.CursorPos()
				if cursor.Line >= 0 && cursor.Line < len(unified.rows) {
					row := unified.rows[cursor.Line]
					switch {
					case row.kind == '-' && row.old > 0:
						side, position = 0, editor.Pos{Line: row.old - 1, Col: cursor.Col}
					case row.new > 0:
						side, position = 1, editor.Pos{Line: row.new - 1, Col: cursor.Col}
					case row.old > 0:
						side, position = 0, editor.Pos{Line: row.old - 1, Col: cursor.Col}
					}
				}
			}
		}
	}
	source := app.fileViewer.sources[side]
	if source == nil || !source.Present {
		side = 1 - side
		source = app.fileViewer.sources[side]
		position = editor.Pos{}
	}
	return source, position
}

func (app *nativeApp) browseDiffFile() {
	if app.repository == nil && app.ssh == nil || app.busy || app.readTask != nil {
		return
	}
	var jump nativeBrowserJump
	if app.ssh != nil && app.diff.Old == nil && app.diff.New == nil {
		jump.file = app.selectedFile
		jump.revision = "WORKTREE"
		if app.screen == "sshHistory" || app.screen == "search" {
			jump.revision = app.commitHash
		} else if app.staged {
			jump.revision = "INDEX"
		}
	} else {
		source, position := app.diffBrowserContext()
		if source == nil || !source.Present {
			return
		}
		jump = nativeBrowserJump{revision: source.Revision, file: source.Path, position: position}
	}
	if jump.file == "" {
		return
	}
	// 跳转直接加载目标版本，避免先启动默认 WORKTREE 读取再取消。
	if app.browser == nil {
		app.browser = newNativeBrowser()
	}
	app.browser.jump = &jump
	app.switchWorkspace("files")
}

func (app *nativeApp) fileDiffPanel(c *ui.Context) {
	panel := ui.Column(c).Fill().MinWidth(0).Disabled(app.readTask != nil)
	panel.Children(func() {
		if app.conflict != nil {
			app.conflictPanel(c)
			return
		}
		if width := panel.LayoutBounds().W; width != app.diffWidth {
			app.diffWidth = width
			c.AnimationFrame()
		}
		if app.diffWidth >= 780 {
			app.diffAutoSplit = true
		} else if app.diffWidth < 740 {
			app.diffAutoSplit = false
		}
		if preview := app.conflictPreview; preview != nil {
			preview.view(c, app)
			return
		}
		hasSources := app.diff.Old != nil && app.diff.New != nil
		full := 0
		if hasSources && app.fileViewer.full {
			full = 1
		}
		ui.Row(c).FillWidth().Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			title := app.selectedFile
			if (app.screen == "history" || app.screen == "sshHistory" || app.screen == "search") && !app.historyWorking {
				title = app.commitFile
				if title == "" {
					title = shortHash(app.commitHash)
				}
			} else if app.screen == "stash" {
				title = locales.StashDiff()
			} else if app.screen == "compare" && app.comparison != nil {
				title = app.comparison.file
			}
			if full == 1 {
				if source := app.fileViewer.sources[app.fileViewer.side]; source != nil {
					title = source.Path
				}
			}
			if app.readTask != nil && app.readTask.kind != nativeReadHistory && app.readTask.kind != nativeReadHistoryPage {
				ui.Spinner(c).Size(14, 14)
				title = app.readTask.label
			}
			ui.Text(c, title).Bold().Grow(1).MinWidth(0).SingleLine().Selectable().Tooltip(title)
			if app.canOpenConflictPreviewEditor() {
				app.conflictEditorButton(c)
			}
			if full == 0 && !hasImageDiff(app.diff) {
				app.diffLayoutControl(c)
			}
			if app.canReviewDiffSelection() || len(app.reviewNotes[app.reviewRepositoryKey()]) > 0 {
				app.reviewNotesControl(c)
			}
			if app.ssh != nil && !hasSources {
				if app.screen == "stash" {
					return
				}
				iconButton(c, locales.BrowseFile(), nativeIcons["file"]).Shrink(0).
					Disabled(app.selectedFile == "" || app.readTask != nil).OnClick(app.browseDiffFile)
				return
			}
			source, _ := app.diffBrowserContext()
			iconButton(c, locales.BrowseFile(), nativeIcons["file"]).Shrink(0).
				Disabled(source == nil || !source.Present || app.busy || app.readTask != nil).
				OnClick(app.browseDiffFile)
			ui.Segmented(c, &full, locales.FileDiff(), locales.FullFile()).
				Label(locales.FileViewMode()).Disabled(!hasSources).Shrink(0).
				OnChange(func() { app.fileViewer.full = full == 1 })
		})
		if full == 1 {
			app.fullFilePanel(c)
			return
		}
		workingFileActions := app.workingFileActions()
		if workingFileActions {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Padding(0, 10).Children(func() {
				app.patchToolbar(c)
			})
		}
		ui.Divider(c)
		app.diffBoundaryNotice(c)
		if app.diff.Generated {
			if !workingFileActions {
				ui.Row(c).Key("generated-diff-disclosure").FillWidth().Padding(8, 12).Children(func() {
					generatedDiffDisclosure(c, &app.fileViewer.generatedExpanded)
				})
			}
			if !app.fileViewer.generatedExpanded {
				return
			}
		}
		if app.imageDiffPanel(c) {
			return
		}
		if hasSources {
			ui.Text(c, fileVersionLabel(app.diff.Old)+" → "+fileVersionLabel(app.diff.New)).
				FontSize(11).TextColor(c.Theme().TextMuted).Padding(4, 12).FillWidth()
		}
		if app.fileViewer.contextChanged {
			ui.Text(c, locales.DiffContextChanged()).Padding(8, 12).TextColor(c.Theme().Warning).FillWidth()
		}
		if app.diff.Truncated {
			ui.Text(c, locales.TruncatedPreview()).Padding(10).TextColor(c.Theme().Warning)
		}
		switch {
		case len(app.diffViews) == 1:
			app.codeDiffView(c, 0, false).Grow(1).FillWidth().MinHeight(0)
		case len(app.diffViews) > 1:
			ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
				for index := range app.diffViews {
					ui.Column(c).Key(index).FillWidth().Children(func() {
						ui.Text(c, app.diffNames[index]).Bold().Padding(10, 14)
						app.codeDiffView(c, index, true).FillWidth()
					})
				}
			})
		case app.rawDiff.Buffer != nil && app.diff.Text != "":
			app.rawDiff.SoftWrap = app.prefs.Wrap
			editor.View(c, &app.rawDiff).Grow(1).FillWidth().MinHeight(0)
		default:
			ui.Column(c).Grow(1).FillWidth().Center().Gap(8).Children(func() {
				message := locales.SelectFileOrCommit()
				if hasSources && app.diff.Text == "" {
					message = locales.EmptyComparison()
				}
				if app.screen == "stash" {
					message = locales.SelectStash()
					if app.ssh != nil && len(app.ssh.stashes) == 0 || app.repository != nil && len(app.repository.stashes) == 0 {
						message = locales.EmptyStashDiff()
					}
				}
				ui.Text(c, message).TextColor(c.Theme().TextMuted)
			})
		}
	})
}

func (app *nativeApp) codeDiffView(c *ui.Context, index int, fit bool) ui.Element {
	diff := app.diffViews[index]
	app.configureDiff(diff)
	diff.FitContent = fit
	c.Key(diff.Layout)
	return app.reviewCodeDiffView(c, index, fit)
}

func (app *nativeApp) fullFilePanel(c *ui.Context) {
	viewer := &app.fileViewer
	source := viewer.sources[viewer.side]
	format := fullFilePreviewFormat(source)
	preview := format != "" && viewer.preview
	var state *editor.State
	if !preview {
		state = viewer.state(viewer.side)
	}
	ui.Row(c).FillWidth().Padding(0, 12, 6).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.MenuButton(c, fileVersionLabel(source), app.fileVersionMenu).Label(locales.FileVersion())
		ui.Button(c, locales.FileHistory()).Disabled(app.busy).OnClick(app.fileHistoryAction)
		ui.Column(c).Grow(1)
		if format != "" {
			label := locales.FilePreview()
			if preview {
				label = locales.ViewImageSource()
			}
			ui.Button(c, label).OnClick(func() { viewer.preview = !viewer.preview })
		}
		if state != nil {
			ui.Button(c, locales.FindInFile()).Disabled(state.Buffer == nil).
				OnClick(func() { state.Run(editor.Find) })
		}
	})
	ui.Divider(c)
	if preview {
		ui.Scroll(c).Key(source).Grow(1).FillWidth().MinHeight(0).Padding(12, 16).Children(func() {
			if format == "html" {
				fullFileHTML(c, source.Text)
			} else {
				markdown.View(c, source.Text, &markdown.Options{HTML: fullFileHTML}).FillWidth()
			}
		})
		return
	}
	if state.Buffer != nil {
		state.SoftWrap = app.prefs.Wrap
		state.Label = locales.FileContentLabel()
		editor.View(c, state).Grow(1).FillWidth().MinHeight(0)
		return
	}
	message := locales.AbsentVersion()
	switch {
	case source != nil && source.Unsupported:
		message = locales.FileContentUnsupported()
	case source != nil && source.Truncated:
		message = locales.FileContentTooLarge()
	case source != nil && source.Binary:
		message = locales.BinaryFile()
	}
	ui.Column(c).Grow(1).FillWidth().Center().Padding(20).Children(func() {
		ui.Text(c, message).TextColor(c.Theme().TextMuted)
	})
}

func fullFilePreviewFormat(source *gitrepo.FileContent) string {
	if source == nil || !source.Present || source.Binary || source.Unsupported || source.Truncated {
		return ""
	}
	switch strings.ToLower(filepath.Ext(source.Path)) {
	case ".md", ".markdown":
		return "markdown"
	case ".htm", ".html":
		return "html"
	}
	return ""
}

func fullFileHTML(c *ui.Context, html string) {
	panel := ui.Column(c).FillWidth()
	content := ui.Local(panel, "html-content", func() string { return richtext.ParseHTML(html).Markdown() })
	if *content != "" {
		panel.Children(func() { markdown.View(c, *content, nil).FillWidth() })
	}
}
