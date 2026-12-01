// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type nativeSelection struct {
	file     string
	staged   bool
	diff     gitrepo.Diff
	patch    gitrepo.Patch
	conflict *gitrepo.Conflict
}

type nativeLine struct {
	ID      int
	Hunk    int
	Text    string
	Checked bool
}

type nativeReadKind uint8

const (
	nativeReadDiff nativeReadKind = iota
	nativeReadHistory
	nativeReadCommit
	nativeReadHistoryPage
	nativeReadInsights
	nativeReadWorktreeSearch
	nativeReadReflog
	nativeReadSubmodules
)

type nativeRead struct {
	label     string
	kind      nativeReadKind
	cancel    context.CancelFunc
	onSuccess func()
}

func (app *nativeApp) cancelRead() {
	if app.browser != nil {
		app.browser.cancelBlame()
	}
	if app.autoFetch != nil {
		app.autoFetch.cancel()
		app.autoFetch = nil
	}
	if app.focusRefresh != nil {
		app.focusRefresh.cancel()
		app.focusRefresh = nil
	}
	if app.readTask != nil {
		app.readTask.cancel()
		app.readTask = nil
		if app.screen == "compare" && app.comparison != nil {
			app.comparison.restoreSelection()
		}
	}
}

func (app *nativeApp) load(label string, kind nativeReadKind, task func(context.Context) (func(), error)) {
	if (app.repository == nil && app.ssh == nil) || app.busy || app.closed {
		return
	}
	app.cancelRead()
	ctx, cancel := context.WithCancel(app.ctx)
	request := &nativeRead{label: label, kind: kind, cancel: cancel}
	previous, done := app.readDone, make(chan struct{})
	repository, ssh, screen := app.repository, app.ssh, app.screen
	app.readTask, app.readDone, app.problem = request, done, ""
	go func() {
		// 等待已取消的读取退出，避免历史搜索注册与 Git 写操作重叠。
		if previous != nil {
			<-previous
		}
		var apply func()
		err := ctx.Err()
		if err == nil {
			apply, err = task(ctx)
		}
		cancel()
		close(done)
		app.post(func() {
			if app.closed || app.readTask != request {
				return
			}
			app.readTask = nil
			if app.repository != repository || app.ssh != ssh || app.screen != screen {
				return
			}
			if apply != nil {
				apply()
			}
			if err == nil && request.onSuccess != nil {
				request.onSuccess()
			}
			if err != nil {
				if kind == nativeReadHistory && screen != "search" {
					app.historyFilter = app.historyResult.filter
				}
				app.problem = err.Error()
				app.showProblemDetails(app.problem)
			}
		})
	}()
}

func (app *nativeApp) readSelection(ctx context.Context, path, file string, staged bool, files []gitrepo.File) (*nativeSelection, error) {
	result := &nativeSelection{file: file, staged: staged}
	for _, entry := range files {
		if entry.Path == file && entry.Conflict {
			conflict, err := app.service.Conflict(ctx, path, file)
			result.conflict = &conflict
			return result, err
		}
	}
	var err error
	result.diff, err = app.service.Diff(ctx, path, file, staged)
	if err != nil {
		return nil, err
	}
	if result.diff.Truncated {
		return result, nil
	}
	result.patch, err = app.service.Patch(ctx, path, file, staged)
	return result, err
}

func (app *nativeApp) selectFile(file string, staged bool) {
	if app.repository == nil {
		return
	}
	path := app.repository.snapshot.Path
	files := app.repository.snapshot.Files
	app.leaveConflict(func() {
		app.load(locales.ReadingDiff(), nativeReadDiff, func(ctx context.Context) (func(), error) {
			selection, err := app.readSelection(ctx, path, file, staged, files)
			return func() {
				app.clearDiff()
				app.selectedFile, app.staged = file, staged
				if err == nil {
					app.setSelection(selection)
				}
			}, err
		})
	})
}

func (app *nativeApp) clearDiff() {
	app.diffReveal, app.diffBoundary = nativeDiffFile{}, nativeDiffBoundary{}
	app.diff, app.patch = gitrepo.Diff{}, gitrepo.Patch{}
	app.diffViews, app.diffNames, app.lineChoices = nil, nil, nil
	app.unifiedDiffs = nil
	app.hunkOffsets = nil
	app.rawDiff = editor.State{}
	app.conflict = nil
	app.conflictPreview = nil
	app.conflictBlocks = nativeConflictBlocks{}
	app.hunk = 0
}

func (app *nativeApp) setSelection(selection *nativeSelection) {
	app.clearDiff()
	app.selectedFile, app.staged = selection.file, selection.staged
	app.patch = selection.patch
	if selection.conflict != nil {
		app.conflict = selection.conflict
		app.conflictEdit = editor.State{
			Buffer: editor.NewBuffer(selection.conflict.Result), SoftWrap: true, Label: locales.MergeResult(),
		}
		for index, side := range []gitrepo.ConflictSide{selection.conflict.Base, selection.conflict.Ours, selection.conflict.Theirs} {
			text := side.Text
			if !side.Present {
				text = locales.VersionAbsent()
			} else if side.Binary {
				text = locales.BinaryFile()
			}
			app.conflictBase[index] = editor.State{Buffer: editor.NewBuffer(text), ReadOnly: true, SoftWrap: true}
			if index > 0 && side.Present && !side.Binary && selection.conflict.Base.Present && !selection.conflict.Base.Binary {
				app.conflictBase[index].DiffBase = app.conflictBase[0].Buffer
			}
		}
		return
	}
	diff := selection.diff
	if selection.patch.Supported {
		// 展示与操作令牌使用同一份稳定补丁；完整版本不匹配时只允许查看和整文件操作。
		diff.Text = selection.patch.Text
	}
	app.setDiff(diff)
	if selection.patch.Supported {
		app.lineChoices = patchLines(selection.patch.Text)
	}
}

func patchLines(text string) []nativeLine {
	var result []nativeLine
	hunk := -1
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "@@ ") {
			hunk++
		} else if hunk >= 0 && (strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-")) {
			result = append(result, nativeLine{ID: len(result), Hunk: hunk, Text: line})
		}
	}
	return result
}

func (app *nativeApp) setDiff(diff gitrepo.Diff) {
	app.diffBoundary = nativeDiffBoundary{}
	app.diff = diff
	app.fileViewer.setSources(diff)
	app.diffViews, app.diffNames = nil, nil
	app.unifiedDiffs = nil
	app.hunkOffsets = nil
	app.conflictPreview = newConflictPreview(diff)
	if app.conflictPreview != nil {
		app.rawDiff = editor.State{}
		return
	}
	patches, err := editor.ParsePatch(diff.Text)
	// 多文件差异的每个 DiffView 都按全文高度排进同一个滚动区，无法虚拟化；
	// 文件过多时退回可虚拟化的原始差异文本。
	if err == nil && !diff.Truncated && len(patches) <= nativeMaxDiffViews {
		for _, patch := range patches {
			if patch.Binary || len(patch.Hunks) == 0 {
				// 混合提交保留完整原始差异，避免隐藏二进制、重命名或权限变更。
				app.diffViews, app.diffNames, app.hunkOffsets = nil, nil, nil
				app.unifiedDiffs = nil
				break
			}
			state := &editor.DiffState{Wrap: app.prefs.Wrap, Indicators: editor.DiffClassic}
			state.SetPatch(patch)
			unified := nativeUnifiedDiff{patch: patch}
			if len(patches) == 1 && diff.Old != nil && diff.New != nil &&
				!diff.Old.Binary && !diff.New.Binary && !diff.Old.Truncated && !diff.New.Truncated &&
				!diff.Old.Unsupported && !diff.New.Unsupported {
				// 保留 Git 生成的增删段，不能因补齐上下文而改变逐行暂存的坐标。
				if err := state.SetPatchFiles(patch, diff.Old.Text, diff.New.Text); err != nil {
					app.fileViewer.contextChanged = true
				} else {
					unified.context = state.Old
				}
			}
			app.diffViews = append(app.diffViews, state)
			app.unifiedDiffs = append(app.unifiedDiffs, unified)
			name := patch.NewName
			if name == "" {
				name = patch.OldName
			}
			app.diffNames = append(app.diffNames, name)
			if len(patches) == 1 {
				app.hunkOffsets = patchHunkOffsets(patch)
			}
		}
	}
	// 原始差异只在没有结构化差异视图时显示（见 fileDiffPanel），其余情况不建 Buffer。
	app.rawDiff = editor.State{}
	if len(app.diffViews) == 0 {
		app.rawDiff = editor.State{
			Buffer: editor.NewBuffer(diff.Text), ReadOnly: true, SoftWrap: app.prefs.Wrap,
			Label: locales.DiffText(), NoScrollPastEnd: true,
		}
	}
}

// nativeMaxDiffViews 是多文件差异逐文件渲染的上限。
const nativeMaxDiffViews = 32

func patchHunkOffsets(patch editor.FilePatch) []int {
	var offsets []int
	runs := 0
	for _, hunk := range patch.Hunks {
		offsets = append(offsets, runs)
		changing := false
		for _, line := range hunk.Lines {
			if line == "" || line[0] == '\\' {
				continue
			}
			edit := line[0] == '+' || line[0] == '-'
			if edit && !changing {
				runs++
			}
			changing = edit
		}
	}
	return offsets
}

func (app *nativeApp) goToPatchHunk() {
	if len(app.diffViews) == 1 && app.hunk < len(app.hunkOffsets) {
		// Native Diff 按连续增删段导航，Git 区块可能包含多段增删。
		app.diffViews[0].GoToHunk(app.hunkOffsets[app.hunk])
		if app.diffViews[0].Layout == editor.DiffUnified {
			app.unifiedDiffs[0].goToHunk(app.hunk)
		}
	}
}

type nativeHistoryRequest struct {
	query, file string
	filter      gitrepo.HistoryFilter
}

func (app *nativeApp) historyRequest() nativeHistoryRequest {
	request := nativeHistoryRequest{query: app.historyQuery, file: app.historyFile, filter: app.historyFilter}
	if app.screen == "search" {
		request.filter.Since, request.filter.Until = "", ""
		if app.searchDateEnabled {
			request.filter.Since, request.filter.Until = app.searchSince.Format(time.DateOnly), app.searchUntil.Format(time.DateOnly)
		}
	}
	return request
}

func (app *nativeApp) searchHistory(more bool) {
	if more && app.historySnapshot == nil {
		// 起点已被 Git 回收，保留已读列表，交给正常刷新重新建立分页。
		app.refresh()
		return
	}
	if app.ssh != nil {
		app.readSSHHistoryPage(more)
		return
	}
	if app.repository == nil || app.busy {
		return
	}
	path, request := app.repository.snapshot.Path, app.historyRequest()
	if more && app.screen == "search" {
		request = app.historyResult
	}
	more = more && request == app.historyResult
	skip := 0
	var snapshot *gitrepo.HistorySnapshot
	limit, kind, label := gitrepo.DefaultHistoryPageSize, nativeReadHistory, locales.SearchingHistory()
	if more {
		skip = app.historyOffset + len(app.history)
		snapshot = app.historySnapshot
		limit, kind, label = gitrepo.MaxHistoryPageSize, nativeReadHistoryPage, locales.LoadingHistory()
		app.historyPagePaused = false
	}
	app.load(label, kind, func(ctx context.Context) (func(), error) {
		page, err := app.service.SearchHistory(ctx, path, request.query, request.file, skip, limit, request.filter, snapshot)
		return func() {
			// 搜索取消或超时时保留已读取结果。
			if err != nil {
				if more {
					app.historyPagePaused = true
					if errors.Is(err, gitrepo.ErrHistorySnapshotExpired) {
						app.historySnapshot = nil
					}
				}
				return
			}
			if more {
				app.historyList.HoldPlace()
				app.history = append(app.history, page.Commits...)
			} else {
				app.history = page.Commits
				app.historyWorking = false
				app.historyOffset, app.viewedRef, app.viewedCommit = 0, nativeRefKey{}, gitrepo.Commit{}
				app.historySelected, app.commitSelected = -1, -1
				// 旧界面的辅助功能节点仍引用列表状态，替换指针而非原地清零。
				app.historyList, app.commitList = &ui.ListState{}, &ui.ListState{}
				app.commitHash, app.commitParent, app.commitFiles, app.commitFile = "", "", nil, ""
				app.clearDiff()
			}
			app.historyResult = request
			app.historySnapshot = page.Snapshot
			app.historyLoaded = true
			app.historyMore = len(page.Commits) == limit
			app.historyPagePaused = false
		}, err
	})
}

func (app *nativeApp) selectCommit(hash string) {
	if app.repository == nil {
		return
	}
	path := app.repository.snapshot.Path
	parent := ""
	if hash == app.commitHash {
		parent = app.commitParent
	}
	app.load(locales.ReadingCommit(), nativeReadCommit, func(ctx context.Context) (func(), error) {
		files, err := app.readCommitFiles(ctx, path, hash, parent)
		if err != nil {
			return func() {
				app.historySelected = slices.IndexFunc(app.history, func(commit gitrepo.Commit) bool { return commit.Hash == app.commitHash })
			}, err
		}
		var diff gitrepo.Diff
		var diffErr error
		file := ""
		if len(files) > 0 {
			file = files[0].Path
			diff, diffErr = app.readCommitFileDiff(ctx, path, hash, parent, file)
		}
		return func() {
			app.viewedRef, app.viewedCommit = nativeRefKey{}, gitrepo.Commit{}
			app.applyCommitSelection(hash, files, file)
			app.commitParent = parent
			if diffErr == nil {
				app.setDiff(diff)
			}
		}, diffErr
	})
}

func (app *nativeApp) readCommitFiles(ctx context.Context, path, hash, parent string) ([]gitrepo.CommitFile, error) {
	if parent == "" {
		return app.service.CommitFiles(ctx, path, hash)
	}
	result, err := app.service.Compare(ctx, path, parent, hash, false)
	return result.Files, err
}

func (app *nativeApp) readCommitFileDiff(ctx context.Context, path, hash, parent, file string) (gitrepo.Diff, error) {
	if parent == "" {
		return app.service.CommitFileDiff(ctx, path, hash, file)
	}
	return app.service.CompareFileDiff(ctx, path, parent, hash, file)
}

func (app *nativeApp) selectCommitParent(commit gitrepo.Commit, parent string) {
	if app.repository == nil && app.ssh == nil || app.busy || app.dialog != nil || app.readTask != nil ||
		app.commitHash != commit.Hash || len(commit.Parents) < 2 || !slices.Contains(commit.Parents, parent) {
		return
	}
	if parent == commit.Parents[0] {
		parent = ""
	}
	if parent == app.commitParent {
		return
	}
	if app.ssh != nil {
		app.loadSSHCommit(commit.Hash, parent)
		return
	}
	path, preferred := app.repository.snapshot.Path, app.commitFile
	app.load(locales.ReadingComparison(), nativeReadCommit, func(ctx context.Context) (func(), error) {
		files, err := app.readCommitFiles(ctx, path, commit.Hash, parent)
		if err != nil {
			return nil, err
		}
		var file string
		var diff gitrepo.Diff
		if len(files) > 0 {
			index := slices.IndexFunc(files, func(entry gitrepo.CommitFile) bool { return entry.Path == preferred })
			file = files[max(0, index)].Path
			diff, err = app.readCommitFileDiff(ctx, path, commit.Hash, parent, file)
			if err != nil {
				return nil, err
			}
		}
		return func() {
			app.applyCommitSelection(commit.Hash, files, file)
			app.commitParent = parent
			app.setDiff(diff)
		}, nil
	})
}

func (app *nativeApp) applyCommitSelection(hash string, files []gitrepo.CommitFile, file string) {
	app.clearDiff()
	app.historyWorking = false
	app.commitHash, app.commitParent, app.commitFiles, app.commitFile = hash, "", files, file
	app.historySelected = slices.IndexFunc(app.history, func(commit gitrepo.Commit) bool { return commit.Hash == hash })
	if app.historySelected >= 0 {
		app.historyList.ScrollIntoView(app.historySelected + app.historyWorkingOffset())
	}
	app.commitSelected = slices.IndexFunc(files, func(entry gitrepo.CommitFile) bool { return entry.Path == file })
	app.commitList = &ui.ListState{}
}

func (app *nativeApp) selectTag(name string, all bool) {
	app.selectHistoryReference("标签", name, all)
}

func (app *nativeApp) selectHistoryReference(kind, name string, all bool) {
	if app.repository == nil || app.busy {
		return
	}
	prefix := "refs/tags/"
	switch kind {
	case "本地分支":
		prefix = "refs/heads/"
	case "远端":
		prefix = "refs/remotes/"
	}
	app.leaveConflict(func() {
		app.switchWorkspace("history")
		path, request := app.repository.snapshot.Path, app.historyResult
		loaded := app.historyLoaded
		if !loaded {
			request = app.historyRequest()
		}
		if all {
			request = nativeHistoryRequest{}
		}
		app.load(locales.ReadingCommit(), nativeReadHistory, func(ctx context.Context) (func(), error) {
			hash, err := app.service.ResolveCreationTarget(ctx, path, prefix+name)
			if err != nil {
				return nil, err
			}
			location, err := app.service.LocateHistory(ctx, path, hash, request.query, request.file, request.filter)
			if err != nil {
				return nil, err
			}
			initialPage := !loaded && len(location.Commits) == 0
			if initialPage {
				page, err := app.service.SearchHistory(ctx, path, request.query, request.file, 0, gitrepo.DefaultHistoryPageSize, request.filter, location.Snapshot)
				if err != nil {
					return nil, err
				}
				location.Commits, location.Snapshot = page.Commits, page.Snapshot
			}
			files, err := app.service.CommitFiles(ctx, path, hash)
			if err != nil {
				return nil, err
			}
			file := ""
			var diff gitrepo.Diff
			if len(files) > 0 {
				file = files[0].Path
				diff, err = app.service.CommitFileDiff(ctx, path, hash, file)
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return func() {
				if len(location.Commits) > 0 || initialPage {
					// 已加载目标时保留当前页与滚动状态，否则切换到目标所在页。
					index := slices.IndexFunc(app.history, func(commit gitrepo.Commit) bool { return commit.Hash == hash })
					if all || initialPage || request != app.historyResult || index < 0 {
						app.history, app.historyOffset = location.Commits, location.Offset
						app.historySnapshot = location.Snapshot
						app.historyMore = len(location.Commits) == gitrepo.DefaultHistoryPageSize
						app.historyPagePaused = false
						app.historyList = &ui.ListState{}
					}
					app.historyResult = request
					if all {
						app.historyQuery, app.historyFile, app.historyFilter = "", "", request.filter
					}
				}
				app.viewedRef = nativeRefKey{repository: path, kind: kind, reference: name}
				app.viewedCommit = location.Commit
				app.historyLoaded = true
				app.refSelected = app.viewedRef
				app.applyCommitSelection(hash, files, file)
				if err == nil {
					app.setDiff(diff)
				}
			}, err
		})
	})
}

func (app *nativeApp) selectCommitFile(file string) {
	if app.ssh != nil {
		if app.readTask != nil && app.readTask.kind != nativeReadDiff {
			return
		}
		for _, entry := range app.commitFiles {
			if entry.Path == file {
				app.selectSSHCommitFile(entry)
				break
			}
		}
		return
	}
	if app.repository == nil || app.readTask != nil && app.readTask.kind != nativeReadDiff {
		return
	}
	path, hash, parent := app.repository.snapshot.Path, app.commitHash, app.commitParent
	app.load(locales.ReadingFileDiff(), nativeReadDiff, func(ctx context.Context) (func(), error) {
		diff, err := app.readCommitFileDiff(ctx, path, hash, parent, file)
		if err != nil {
			return func() {
				app.commitSelected = slices.IndexFunc(app.commitFiles, func(entry gitrepo.CommitFile) bool { return entry.Path == app.commitFile })
			}, err
		}
		return func() {
			app.clearDiff()
			app.commitFile = file
			for index, entry := range app.commitFiles {
				if entry.Path == file {
					app.commitSelected = index
					break
				}
			}
			app.setDiff(diff)
		}, nil
	})
}

func (app *nativeApp) selectStash(hash string) {
	if app.ssh != nil {
		repo := app.ssh.repo
		app.load(locales.ReadingStash(), nativeReadDiff, func(ctx context.Context) (func(), error) {
			diff, err := repo.StashDiff(ctx, hash)
			if err != nil {
				return nil, err
			}
			return func() {
				app.clearDiff()
				app.stashHash = hash
				app.setDiff(diff)
			}, nil
		})
		return
	}
	if app.repository == nil {
		return
	}
	path := app.repository.snapshot.Path
	app.load(locales.ReadingStash(), nativeReadDiff, func(ctx context.Context) (func(), error) {
		diff, err := app.service.StashDiff(ctx, path, hash)
		return func() {
			app.clearDiff()
			app.stashHash = hash
			if err == nil {
				app.setDiff(diff)
			}
		}, err
	})
}

func (app *nativeApp) applyHunk() {
	if len(app.patch.Hunks) == 0 || !app.canApplyPatch() {
		return
	}
	file, staged, token, id := app.selectedFile, app.staged, app.patch.Token, app.hunk
	app.mutate(locales.ApplyingHunk(), func(ctx context.Context, path string) error {
		return app.service.ApplyHunk(ctx, path, file, staged, token, id)
	})
}

func (app *nativeApp) applyLines() {
	if !app.canApplyPatch() {
		return
	}
	var ids []int
	for _, line := range app.lineChoices {
		if line.Checked {
			ids = append(ids, line.ID)
		}
	}
	if len(ids) == 0 {
		app.problem = locales.SelectOneLine()
		return
	}
	file, staged, token := app.selectedFile, app.staged, app.patch.Token
	app.mutateForm(app.dialog, locales.ApplyingLines(), func(ctx context.Context, path string) error {
		return app.service.ApplyLines(ctx, path, file, staged, token, ids)
	})
}

func shortHash(hash string) string { return hash[:min(8, len(hash))] }
