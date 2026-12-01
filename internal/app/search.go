// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
)

type nativeHistoryState struct {
	history              []gitrepo.Commit
	historyQuery         string
	historyFile          string
	historyMore          bool
	historyPagePaused    bool
	historyOffset        int
	historySnapshot      *gitrepo.HistorySnapshot
	historyFilter        gitrepo.HistoryFilter
	historyResult        nativeHistoryRequest
	historyLoaded        bool
	historyRepository    *repositoryView
	historySelected      int
	historyTableSelected int
	historyWorking       bool
	historyGraph         []historyGraphRow
	historyGraphSource   *gitrepo.Commit
	historyGraphCache    *historyGraphCache
	historyList          *ui.ListState
	commitHash           string
	commitParent         string // 空值表示按默认规则与第一父比较，也适用于根提交。
	viewedRef            nativeRefKey
	viewedCommit         gitrepo.Commit
	commitFiles          []gitrepo.CommitFile
	commitFile           string
	commitList           *ui.ListState
	commitSelected       int
	savedDiff            gitrepo.Diff
	savedFile            string
	savedStaged          bool
}

func newNativeHistoryState() nativeHistoryState {
	return nativeHistoryState{
		historySelected: -1, commitSelected: -1,
		historyList: &ui.ListState{}, commitList: &ui.ListState{},
	}
}

func (app *nativeApp) switchWorkspace(screen string) {
	if app.ssh != nil && screen == "changes" {
		app.switchSSH("screen:sshChanges")
		return
	}
	if app.screen == screen {
		return
	}
	app.cancelRead()
	if app.screen == "history" || app.screen == "sshHistory" || app.screen == "search" {
		app.historyRepository = app.repository
		app.savedDiff, app.savedFile, app.savedStaged = app.diff, app.selectedFile, app.staged
		if app.screen == "history" || app.screen == "sshHistory" {
			app.browseState = app.nativeHistoryState
		} else {
			app.searchState = app.nativeHistoryState
		}
	}
	if screen == "files" {
		if app.browser == nil {
			app.browser = newNativeBrowser()
		}
		app.browser.previous, app.browser.history = app.screen, app.nativeHistoryState
		app.nativeHistoryState = newNativeHistoryState()
		app.screen = screen
		if jump := app.browser.jump; jump != nil {
			app.browser.jump = nil
			app.loadBrowser(jump.revision, jump.file, &jump.position)
		} else {
			app.loadBrowser(app.browser.revision, app.browser.file, nil)
		}
		return
	}
	if app.screen == "files" && app.browser != nil && app.browser.previous == screen {
		app.screen, app.nativeHistoryState = screen, app.browser.history
		app.browser.previous = ""
		return
	}
	app.clearDiff()
	app.selectedFile, app.stashHash = "", ""
	app.refSelected = nativeRefKey{}
	app.screen = screen
	switch screen {
	case "insights":
		app.nativeHistoryState = newNativeHistoryState()
		app.refreshInsights(false)
		return
	case "worktrees":
		app.nativeHistoryState = newNativeHistoryState()
		if app.worktrees == nil {
			app.worktrees = &nativeWorktrees{selected: -1, list: &ui.ListState{}}
		}
		return
	case "compare":
		app.nativeHistoryState = newNativeHistoryState()
		if app.comparison == nil {
			app.comparison = &nativeComparison{base: "HEAD", target: "HEAD", selected: -1, list: &ui.ListState{}}
		}
		app.setDiff(app.comparison.diff)
		return
	case "history", "sshHistory":
		app.nativeHistoryState = app.browseState
	case "search":
		app.nativeHistoryState = app.searchState
	default:
		app.nativeHistoryState = newNativeHistoryState()
		return
	}
	app.selectedFile, app.staged = app.savedFile, app.savedStaged
	app.setDiff(app.savedDiff)
}

func (app *nativeApp) historyNeedsRefresh() bool {
	previous, current := app.historyRepository, app.repository
	return app.historyWorking || previous == nil || previous.snapshot.Head != current.snapshot.Head ||
		!slices.Equal(previous.branches, current.branches) || !slices.Equal(previous.tags, current.tags) ||
		!slices.Equal(previous.stashes, current.stashes)
}

func (app *nativeApp) searchControls(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(8, 10).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			labels := []string{locales.SearchAllContent(), locales.CommitMessage(), locales.CommitID(),
				locales.ReferenceBranch(), locales.SearchFileChanges(), locales.SearchUser()}
			modes := []string{"", "message", "hash", "branch", "changes", "author"}
			mode := labels[0]
			for index, value := range modes {
				if value == app.historyFilter.Mode {
					mode = labels[index]
				}
			}
			ui.Select(c, &mode, labels).Width(120).Label(locales.SearchType()).Disabled(app.busy).
				OnChange(func() {
					for index, label := range labels {
						if mode == label {
							app.historyFilter.Mode = modes[index]
						}
					}
				})
			input := ui.TextInput(c, &app.historyQuery).Search().Bind(&app.searchInput).
				Placeholder(app.searchPlaceholder()).Label(locales.SearchHistory()).Grow(2).MinWidth(100)
			if !app.historyLoaded {
				input.AutoFocus()
			}
			submitted := input.Submitted()
			pathSubmitted := ui.TextInput(c, &app.historyFile).Placeholder(locales.OptionalFilePath()).Label(locales.OptionalFilePath()).
				Grow(1).MinWidth(140).Submitted()
			ui.Checkbox(c, &app.searchDateEnabled, locales.SearchDateRange())
			if ui.PrimaryButton(c, locales.Search()).Label(locales.RunSearch()).Disabled(app.busy).Clicked() || submitted || pathSubmitted {
				app.executeSearch()
			}
			app.historyReadControls(c)
		})
		if app.searchDateEnabled {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if app.searchSince.IsZero() {
					app.searchUntil = time.Now()
					app.searchSince = app.searchUntil.AddDate(0, -1, 0)
				}
				ui.DateInput(c, &app.searchSince).Width(135).Label(locales.SearchStartDate())
				ui.Text(c, locales.SearchDateTo()).FontSize(12).TextColor(c.Theme().TextMuted)
				ui.DateInput(c, &app.searchUntil).Width(135).Label(locales.SearchEndDate())
			})
		}
		if app.searchDateEnabled && app.searchSince.Format(time.DateOnly) > app.searchUntil.Format(time.DateOnly) {
			app.inlineProblem(c, locales.SearchInvalidDates())
		}
	})
}

func (app *nativeApp) executeSearch() {
	app.setSearchMode(nativeSearchCommits)
	request := app.historyRequest()
	if request.filter.Since != "" && request.filter.Until != "" && request.filter.Since > request.filter.Until {
		return
	}
	app.searchHistory(false)
}

func (app *nativeApp) searchPlaceholder() string {
	switch app.historyFilter.Mode {
	case "message":
		return locales.SearchMessages()
	case "hash":
		return locales.SearchSHA()
	case "branch":
		return locales.SearchBranches()
	case "changes":
		return locales.SearchChangedLines()
	case "author":
		return locales.SearchAuthors()
	default:
		return locales.SearchHistory()
	}
}

func (app *nativeApp) revealHistoryCommit(hash string) {
	if app.ssh != nil {
		if !app.busy && app.readTask == nil {
			app.startSSHHistory(hash, "")
		}
		return
	}
	if app.repository == nil || app.busy || app.readTask != nil {
		return
	}
	fromHistory := app.screen == "history"
	if fromHistory && app.historyGraphCache.commit(app.history, hash) != nil {
		app.selectCommit(hash)
		return
	}
	app.switchWorkspace("history")
	path := app.repository.snapshot.Path
	request := nativeHistoryRequest{filter: app.historyFilter}
	if fromHistory && app.historyLoaded {
		request = app.historyResult
	}
	app.load(locales.ReadingCommit(), nativeReadHistory, func(ctx context.Context) (func(), error) {
		location, err := app.service.LocateHistory(ctx, path, hash, request.query, request.file, request.filter)
		if err == nil && len(location.Commits) == 0 && request != (nativeHistoryRequest{}) {
			request = nativeHistoryRequest{}
			location, err = app.service.LocateHistory(ctx, path, hash, "", "", request.filter)
		}
		if err != nil {
			return nil, err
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
		return func() {
			app.history, app.historyOffset = location.Commits, location.Offset
			app.historySnapshot = location.Snapshot
			app.historyMore, app.historyLoaded = len(location.Commits) == gitrepo.DefaultHistoryPageSize, true
			app.historyPagePaused = false
			app.historyQuery, app.historyFile, app.historyFilter = request.query, request.file, request.filter
			app.historyResult = request
			app.viewedRef, app.viewedCommit = nativeRefKey{}, location.Commit
			app.historyList = &ui.ListState{}
			app.applyCommitSelection(hash, files, file)
			if err == nil {
				app.setDiff(diff)
			}
		}, err
	})
}

func (app *nativeApp) searchSummary() string {
	if !app.historyLoaded {
		return locales.SearchStartHint()
	}
	if app.historyRequest() != app.historyResult {
		return locales.SearchConditionsChanged()
	}
	return locales.SearchResultCount(fmt.Sprint(len(app.history)))
}
