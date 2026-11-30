// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ysicing/51code/internal/aikeychain"
	"github.com/ysicing/51code/internal/commitai"
	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/internal/workspace"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type nativePreferences struct {
	Git                  gitrepo.ExecutableOptions    `json:"git,omitempty"`
	GitignoreTemplate    string                       `json:"gitignoreTemplate"`
	LFS                  gitrepo.ExecutableOptions    `json:"lfs,omitempty"`
	LFSIntegration       bool                         `json:"lfsIntegration"`
	LargeFileChecks      bool                         `json:"largeFileChecks"`
	LargeFileMiB         int                          `json:"largeFileMiB"`
	RepositoryGit        map[string]nativeGitOverride `json:"repositoryGit,omitempty"`
	LibraryOrder         string                       `json:"libraryOrder,omitempty"`
	Sidebar              float32                      `json:"sidebar"`
	Files                float32                      `json:"files"`
	History              float32                      `json:"history"`
	HistoryFiles         float32                      `json:"historyFiles"`
	ChangesSplit         float32                      `json:"changesSplit,omitempty"`
	Split                bool                         `json:"split"`
	DiffLayout           string                       `json:"diffLayout,omitempty"`
	Wrap                 bool                         `json:"wrap"`
	FileSort             string                       `json:"fileSort"`
	FileDescending       bool                         `json:"fileDescending"`
	FileTree             bool                         `json:"fileTree"`
	DoubleClickStage     bool                         `json:"doubleClickStage"`
	HistoryDate          string                       `json:"historyDate,omitempty"`
	Drafts               map[string]string            `json:"drafts"`
	Appearance           string                       `json:"appearance"`
	TerminalApplication  string                       `json:"terminalApplication,omitempty"`
	LastDirectory        string                       `json:"lastDirectory,omitempty"`
	StartupPage          string                       `json:"startupPage,omitempty"`
	LastRepository       string                       `json:"lastRepository,omitempty"`
	AutoRefreshFiles     bool                         `json:"autoRefreshFiles"`
	AutoFetchRemotes     bool                         `json:"autoFetchRemotes"`
	AutoFetchMinutes     int                          `json:"autoFetchMinutes,omitempty"`
	Trash                nativeTrashPreferences       `json:"trash,omitempty"`
	SidebarItems         nativeSidebarItems           `json:"sidebarItems"`
	Shortcuts            nativeShortcuts              `json:"shortcuts"`
	UpdateCheckFrequency string                       `json:"updateCheckFrequency"`
	AI                   commitai.Options             `json:"ai"`
	AIConsent            bool                         `json:"aiConsent"`
	SecretScanEnabled    bool                         `json:"secretScanEnabled,omitempty"`
	RepositoryAI         map[string]nativeAIOverride  `json:"repositoryAI,omitempty"`
}

type repositoryView struct {
	snapshot gitrepo.Snapshot
	branches []gitrepo.Branch
	tags     []gitrepo.Tag
	remotes  []gitrepo.RemoteConfig
	stashes  []gitrepo.Stash
}

type nativeApp struct {
	nativeHistoryState
	ssh               *nativeSSHWorkspace
	browseState       nativeHistoryState
	searchState       nativeHistoryState
	searchInput       ui.Handle
	searchDateEnabled bool
	searchSince       time.Time
	searchUntil       time.Time
	service           *RepositoryService
	desktop           *nativeDesktop
	win               *mygo.Window
	ctx               context.Context
	cancel            context.CancelFunc
	post              func(func())
	// runOnMain 在主线程同步执行且不重绘，供纯调度逻辑使用；见 postQuiet。
	runOnMain             func(func())
	closed                bool
	busy                  bool
	operationCancel       context.CancelFunc
	remoteProgress        *nativeRemoteProgress
	largeFileAcknowledged map[string]map[string]string
	lfsState              *nativeLFSState
	readOnlyBusy          bool
	scanning              bool
	readTask              *nativeRead
	focusRefresh          *nativeRead
	focusError            string
	autoFetch             *nativeRead
	autoFetchDone         <-chan struct{}
	autoFetchError        string
	background            *nativeRepositoryBackground
	watchDirectories      []string
	watchFiles            func(context.Context, string, mygo.FileWatchOptions) (repositoryFileWatcher, error)
	// watchRetryDelays 为空时使用 defaultRepositoryWatchRetryDelays，测试可缩短。
	watchRetryDelays      []time.Duration
	readDone              <-chan struct{}
	writable              bool
	status                string
	problem               string
	library               workspace.Library
	languages             *nativeRepositoryLanguages
	commitGraphs          *nativeCommitGraphs
	insights              *nativeInsights
	group                 string
	remoteLibrary         bool
	remoteQuery           string
	query                 string
	screen                string
	repository            *repositoryView
	selectedFile          string
	staged                bool
	fileQuery             string
	fileFilter            string
	fileCollapsed         map[string]bool
	selectedFiles         map[string]bool
	stashHash             string
	diff                  gitrepo.Diff
	diffReveal            nativeDiffFile
	diffBoundary          nativeDiffBoundary
	patch                 gitrepo.Patch
	diffViews             []*editor.DiffState
	diffNames             []string
	unifiedDiffs          []nativeUnifiedDiff
	hunkOffsets           []int
	rawDiff               editor.State
	fileViewer            nativeFileViewer
	reviewedFiles         map[revisionReviewScope]map[string]bool
	reviewNotes           nativeReviewNotes
	browser               *nativeBrowser
	searchMode            int
	contentSearch         nativeWorktreeSearch
	pathSearch            nativeWorktreeSearch
	comparison            *nativeComparison
	worktrees             *nativeWorktrees
	submodules            nativeSubmodules
	fileMetrics           nativeFileMetrics
	diffWidth             float32
	diffAutoSplit         bool
	lineChoices           []nativeLine
	conflict              *gitrepo.Conflict
	conflictEdit          editor.State
	conflictBase          [3]editor.State
	conflictBlocks        nativeConflictBlocks
	conflictPreviewHeight float32
	conflictPreview       *nativeConflictPreview
	hunk                  int
	dialog                *nativeDialog
	trashUndo             nativeTrashUndo
	repositoryTrash       nativeTrashList
	scanResult            *workspace.ScanResult
	scanSelected          map[string]bool
	prefs                 *nativePreferences
	stateFile             string
	settingsError         string
	memoryDiagnostics     nativeMemoryDiagnostics
	shortcutRecording     *string
	settingsAutoChecks    bool
	settingsAutoDownloads bool
	availableVersion      string
	stopUpdater           func()
	stopLocale            func()
	chosenLanguage        string
	chooseLanguage        func(string)
	openDialog            func(mygo.OpenDialogOptions) ([]string, error)
	closeMessage          func(mygo.MessageOptions) (mygo.MessageResult, error)
	discoverTerminals     func() ([]nativeTerminalApplication, error)
	terminalApplications  []nativeTerminalApplication
	ai                    *nativeCommitAI
	aiEditor              *nativeAISettings
	// identityEditor 记录打开中的身份编辑器，退出时据此确认未保存的修改。
	identityEditor     *nativeIdentityEditor
	changesSplit       float32
	changesSplitTarget float32
	aiKeys             interface {
		Load(string) (string, error)
		Save(string, string) error
		Delete(string) error
	}
	commitInput   ui.Handle
	draftRevision uint64

	refCollapsed map[nativeRefKey]bool
	refSelected  nativeRefKey
}

func newNativeApp(service *RepositoryService, stateFile string) *nativeApp {
	ctx, cancel := context.WithCancel(context.Background())
	app := &nativeApp{
		service: service, ctx: ctx, cancel: cancel, stateFile: stateFile,
		aiKeys: aikeychain.Store{Service: "com.ysicing.xsourcetree.ai"},
		screen: "library", library: service.Library(), selectedFiles: map[string]bool{},
		prefs: &nativePreferences{
			Sidebar: 226, Files: 360, History: 56, HistoryFiles: 280, Wrap: true, DiffLayout: "auto", Drafts: map[string]string{},
			Appearance: appearanceSystem, Shortcuts: defaultNativeShortcuts(),
			StartupPage: "library", AutoRefreshFiles: true, AutoFetchMinutes: 15, DoubleClickStage: true,
			LFSIntegration: true, LargeFileChecks: true, LargeFileMiB: 50,
			GitignoreTemplate: defaultGitignoreTemplate,
			SidebarItems:      nativeSidebarItems{Insights: true, Search: true, Compare: true, Stash: true, Worktrees: true, Submodules: true},
		},
		nativeHistoryState: newNativeHistoryState(),
		browseState:        newNativeHistoryState(), searchState: newNativeHistoryState(),
		refCollapsed: make(map[nativeRefKey]bool), fileCollapsed: make(map[string]bool),
		chooseLanguage: mygo.App.SetLocale,
		openDialog:     mygo.Dialog.Open,
		closeMessage:   mygo.Dialog.Message,
	}
	if service != nil && service.manager != nil {
		if err := service.manager.LoadProblem(); err != nil {
			app.problem = err.Error()
		}
	}
	if data, err := os.ReadFile(stateFile); err == nil {
		stored := struct {
			*nativePreferences
			ByName     bool    `json:"byName"`
			Split      *bool   `json:"split"`
			DiffLayout *string `json:"diffLayout"`
		}{nativePreferences: app.prefs}
		if err := json.Unmarshal(data, &stored); err != nil {
			app.problem = locales.LoadPreferencesFailed()
			// 退出和任何设置变更都会保存偏好；先保留损坏文件的副本，避免草稿与 AI 配置被默认值覆盖。
			// 无法备份时停用保存，宁可丢弃本次会话的偏好也不覆盖原文件。
			backup := stateFile + ".corrupt-" + time.Now().Format("20060102-150405")
			if os.WriteFile(backup, data, 0600) != nil {
				app.stateFile = ""
			}
		}
		if app.prefs.FileSort == "" && stored.ByName {
			app.prefs.FileSort = "name"
		}
		if stored.Split != nil {
			app.prefs.Split = *stored.Split
			if stored.DiffLayout == nil {
				app.prefs.DiffLayout = "unified"
				if *stored.Split {
					app.prefs.DiffLayout = "split"
				}
			}
		}
		if stored.DiffLayout != nil {
			app.prefs.DiffLayout = *stored.DiffLayout
		}
	}
	switch app.prefs.DiffLayout {
	case "auto", "unified", "split":
	default:
		app.prefs.DiffLayout = "auto"
	}
	switch app.prefs.FileSort {
	case "path", "name", "status":
	default:
		app.prefs.FileSort = "path"
	}
	app.prefs.Sidebar = clampSize(app.prefs.Sidebar, 226, 180, 400)
	app.prefs.Files = clampSize(app.prefs.Files, 360, 260, 640)
	app.prefs.History = clampSize(app.prefs.History, 56, 30, 70)
	app.prefs.HistoryFiles = clampSize(app.prefs.HistoryFiles, 280, 180, 440)
	app.prefs.ChangesSplit = clampSize(app.prefs.ChangesSplit, 0, 0, 100)
	if app.prefs.Drafts == nil {
		app.prefs.Drafts = map[string]string{}
	}
	normalizeNativePreferences(app.prefs)
	normalizeGitFeatures(app.prefs)
	commitai.Normalize(&app.prefs.AI)
	if app.prefs.RepositoryAI == nil {
		app.prefs.RepositoryAI = map[string]nativeAIOverride{}
	}
	return app
}

func clampSize(value, fallback, minimum, maximum float32) float32 {
	if value < minimum || value > maximum {
		return fallback
	}
	return value
}

func (app *nativeApp) open() {
	gitrepo.ConfigureExecutable(app.gitExecutableOptions())
	gitrepo.ConfigureLFSExecutable(app.lfsExecutableOptions())
	app.chosenLanguage = mygo.App.ChosenLocale()
	title, stateKey := "51Code", "main"
	if app.desktop != nil {
		title = locales.LocalRepositories() + " — 51Code"
		stateKey = "library"
		if app.ssh != nil {
			title = app.ssh.title() + " — 51Code"
			stateKey = repositoryWindowKey(app.ssh.address())
		}
		if app.repository != nil {
			title = app.repository.snapshot.Name + " — 51Code"
			stateKey = repositoryWindowKey(app.repository.snapshot.Path)
		}
	}
	app.win = mygo.NewWindow(mygo.WindowOptions{
		Title: title, Width: 1320, Height: 860, MinWidth: 1024, MinHeight: 680,
		TitleBarStyle: platformTitleBarStyle(), TitleBarHeight: 52,
		BackgroundColor: appearanceBackground(app.prefs.Appearance), StateKey: stateKey,
		Content: ui.View(app.view),
	})
	app.win.SetWindowButtonsTheme(appearanceThemeSource(app.prefs.Appearance))
	app.post = app.win.Update
	app.runOnMain = mygo.RunOnMain
	app.discoverTerminals = discoverTerminalApplications
	app.watchFiles = func(ctx context.Context, path string, options mygo.FileWatchOptions) (repositoryFileWatcher, error) {
		return mygo.WatchFiles(ctx, path, options)
	}
	app.stopLocale = mygo.App.OnLocaleChanged(func(_ string) {
		app.post(func() {
			if !app.closed {
				app.chosenLanguage = mygo.App.ChosenLocale()
			}
		})
	})
	app.availableVersion = updater.AvailableVersion()
	app.stopUpdater = updater.OnChange(func() {
		app.post(func() {
			if !app.closed {
				app.availableVersion = updater.AvailableVersion()
			}
		})
	})
	protectWindowClose(app.win, app)
	app.win.OnClosed(func() {
		app.stopShortcutRecording()
		app.closed = true
		app.stopSSHStats()
		app.stopRepositoryBackground()
		app.cancelRead()
		app.stopCommitAI()
		app.cancel()
		// fetch 会写引用和对象；进程退出前等取消清理完成，完成信号不依赖界面回调。
		if app.autoFetchDone != nil {
			<-app.autoFetchDone
		}
		if app.stopUpdater != nil {
			app.stopUpdater()
			app.stopUpdater = nil
		}
		if app.stopLocale != nil {
			app.stopLocale()
			app.stopLocale = nil
		}
		if app.desktop != nil {
			app.desktop.remove(app)
		}
	})
	app.win.OnFocus(func() {
		if app.desktop != nil {
			app.desktop.active = app
		}
		app.refreshOnFocus()
		app.startSSHStats()
	})
	app.win.OnBlur(app.stopSSHStats)
	app.win.OnHide(app.stopSSHStats)
	app.win.OnMinimize(app.stopSSHStats)
	if app.ssh != nil && app.win.IsFocused() {
		app.startSSHStats()
	}
	cacheDir := ""
	if directory, err := repositoryCacheRoot(); err == nil {
		cacheDir = filepath.Join(directory, "repository-languages")
	}
	if app.repository == nil && app.ssh == nil {
		app.startRepositoryLanguages(cacheDir)
	}
	app.startCommitGraphs()
	if app.desktop == nil {
		app.restoreStartupRepository()
	} else if app.repository != nil {
		app.maintainCommitGraph(app.repository.snapshot.Path)
		app.restartRepositoryBackground()
	}
}

func platformTitleBarStyle() mygo.TitleBarStyle {
	if runtime.GOOS == "darwin" {
		return mygo.TitleBarHiddenInset
	}
	return mygo.TitleBarDefault
}

func (app *nativeApp) savePreferences() error {
	if app.stateFile == "" {
		return nil
	}
	data, err := json.MarshalIndent(app.prefs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(app.stateFile), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(app.stateFile), ".native-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	// rename 前落盘，避免断电后留下空文件。
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), app.stateFile); err != nil {
		return err
	}
	if app.desktop != nil {
		app.desktop.preferencesChanged(app)
	}
	return nil
}

// 后台任务只返回结果；界面状态统一经 Window.Update 在主线程修改。
func (app *nativeApp) run(label string, task func(context.Context) (func(), error)) {
	app.runTask(label, false, task)
}

// 只读任务可在窗口关闭后随 app.ctx 取消；写操作必须完成后才能退出。
func (app *nativeApp) runTask(label string, readOnly bool, task func(context.Context) (func(), error)) {
	if app.busy || app.closed || app.desktop != nil && (app.desktop.checkingQuit || app.desktop.quitting) {
		return
	}
	app.cancelRead()
	previous := app.readDone
	app.remoteProgress = nil
	app.busy, app.status, app.problem = true, label, ""
	app.readOnlyBusy = readOnly
	dialog := app.dialog
	go func() {
		if previous != nil {
			<-previous
		}
		apply, err := task(app.ctx)
		app.post(func() {
			if app.closed {
				return
			}
			app.busy, app.readOnlyBusy, app.status = false, false, ""
			// 用户操作后外部工具常随之改动仓库（如构建、格式化），恢复监听刷新的灵敏度。
			if app.background != nil {
				app.background.refreshDelay = 0
			}
			if apply != nil {
				apply()
			}
			app.refreshRepositoryLanguages(false)
			if err != nil {
				app.problem = err.Error()
				if dialog != nil && app.dialog == dialog {
					dialog.problem = err.Error()
				}
				var partial *gitrepo.BranchDeletionPartialError
				if (app.remoteProgress == nil || !app.remoteProgress.failed) &&
					(!errors.Is(err, context.Canceled) || errors.As(err, &partial)) {
					app.showProblemDetails(app.problem)
				}
			}
			if app.desktop != nil {
				app.reconcileSidebar()
			}
			// 忙碌期间洞察读取会被跳过或取消，任务结束后补读；缓存键含提交 SHA，引用未变时直接命中缓存。
			if app.screen == "insights" && app.insights != nil {
				app.insights.checked = time.Time{}
				app.refreshInsights(false)
			}
			if app.desktop != nil {
				app.desktop.refreshLibraries()
			}
		})
	}()
}

func (app *nativeApp) readRepository(ctx context.Context, path string, open bool) (*repositoryView, error) {
	result := &repositoryView{}
	var err error
	if open {
		result.snapshot, err = app.service.Open(ctx, path)
	} else {
		result.snapshot, err = app.service.Snapshot(ctx, path)
	}
	if err != nil {
		return nil, err
	}
	path = result.snapshot.Path
	refs, err := app.service.References(ctx, path)
	if err != nil {
		return nil, err
	}
	result.branches, result.tags, result.stashes = refs.Branches, refs.Tags, refs.Stashes
	if result.remotes, err = app.service.RemoteConfigs(ctx, path); err != nil {
		return nil, err
	}
	if open {
		if _, err := app.service.MarkRepositoryOpened(ctx, path); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (app *nativeApp) adopt(result *repositoryView) {
	if app.repository == nil || app.repository.snapshot.Path != result.snapshot.Path {
		app.stopCommitAI()
		app.comparison = nil
		app.browser = nil
		app.searchMode = nativeSearchCommits
		app.contentSearch, app.pathSearch = nativeWorktreeSearch{}, nativeWorktreeSearch{}
		app.worktrees = nil
		app.submodules = nativeSubmodules{}
		app.repositoryTrash = nativeTrashList{}
		app.insights = nil
		app.fileViewer.generatedExpanded = false
	}
	app.repository, app.writable = result, true
	app.fileMetrics = nativeFileMetrics{}
	app.library = app.service.Library()
	app.selectedFiles = map[string]bool{}
	app.selectedFile = ""
	app.clearDiff()
}

func (app *nativeApp) openRepository(path string) {
	if app.desktop != nil {
		app.desktop.openRepository(app, path)
		return
	}
	app.leaveConflict(func() {
		if !app.busy {
			app.stopCommitAI()
		}
		watch := app.watchFiles != nil
		app.run(locales.OpeningRepository(), func(ctx context.Context) (func(), error) {
			result, err := app.readRepository(ctx, path, true)
			if err != nil {
				return app.repositoryOpenFailure(path, err)
			}
			var directories []string
			var watchErr error
			if watch {
				directories, watchErr = app.service.WatchDirectories(ctx, result.snapshot.Path)
			}
			return func() {
				if app.repository == nil || app.repository.snapshot.Path != result.snapshot.Path {
					app.fileQuery, app.fileFilter = "", ""
					clear(app.fileCollapsed)
				}
				app.adopt(result)
				app.screen, app.selectedFile = "changes", ""
				app.history, app.commitHash, app.commitParent, app.commitFiles, app.stashHash = nil, "", "", nil, ""
				app.historyOffset, app.viewedRef, app.viewedCommit = 0, nativeRefKey{}, gitrepo.Commit{}
				app.historyGraph, app.historyGraphSource = nil, nil
				app.historyWorking = false
				app.historySelected, app.commitSelected = -1, -1
				app.nativeHistoryState = newNativeHistoryState()
				app.browseState, app.searchState = newNativeHistoryState(), newNativeHistoryState()
				app.searchDateEnabled = false
				app.searchSince, app.searchUntil = time.Time{}, time.Time{}
				app.maintainCommitGraph(result.snapshot.Path)
				app.watchDirectories = directories
				app.restartRepositoryBackground()
				if watchErr != nil && app.prefs.AutoRefreshFiles && app.background != nil {
					app.reportWatchFailure(app.background, watchErr)
				}
				if !result.snapshot.LinkedWorktree && app.prefs.LastRepository != result.snapshot.Path {
					app.prefs.LastRepository = result.snapshot.Path
					if err := app.savePreferences(); err != nil {
						app.problem = locales.SaveSettingsError(err.Error())
					}
				}
			}, nil
		})
	})
}

func (app *nativeApp) refresh() {
	if app.busy {
		return
	}
	if app.ssh != nil {
		app.refreshSSH()
		return
	}
	if app.screen == "library" && app.remoteLibrary {
		app.library = app.service.Library()
		return
	}
	if app.screen == "library" || app.repository == nil {
		app.runTask(locales.RefreshingLibrary(), true, func(ctx context.Context) (func(), error) {
			library, err := app.service.RefreshLibrary(ctx)
			return func() {
				// 失败时返回的是空列表，不能覆盖现有列表，否则语言缓存会按空列表被全部清理。
				if err != nil {
					return
				}
				app.library = library
				app.refreshRepositoryLanguages(true)
			}, err
		})
		return
	}
	if app.screen == "files" {
		app.refreshRepositoryView(false)
		return
	}
	if app.screen == "search" && app.searchMode != nativeSearchCommits {
		paths := app.searchMode == nativeSearchPaths
		state := &app.contentSearch
		if paths {
			state = &app.pathSearch
		}
		app.leaveConflict(func() {
			app.pathSearch.invalidateQuickPaths()
			app.mutateFormResult(nil, locales.Refreshing(), nil, func(error) {
				if app.writable && (paths || state.submitted) {
					app.startWorktreeSearch(state, paths, false)
				}
			})
		})
		return
	}
	app.leaveConflict(func() { app.mutate(locales.Refreshing(), nil) })
}

func (app *nativeApp) mutate(label string, operation func(context.Context, string) error) {
	app.mutateForm(nil, label, operation)
}

func (app *nativeApp) mutateForm(dialog *nativeDialog, label string, operation func(context.Context, string) error) {
	app.mutateFormResult(dialog, label, operation, nil)
}

func (app *nativeApp) mutateFormResult(dialog *nativeDialog, label string, operation func(context.Context, string) error, completed func(error)) {
	if app.repository == nil || app.busy || (operation != nil && !app.writable) {
		return
	}
	if operation != nil {
		app.stopCommitAI()
	}
	path, screen, file, staged := app.repository.snapshot.Path, app.screen, app.selectedFile, app.staged
	wasWorking := screen == "history" && app.historyWorking
	trashDays := app.prefs.Trash.days()
	historyRequest := app.historyRequest()
	historyScreen := screen == "history" || screen == "search" && app.historyLoaded
	if screen == "search" || wasWorking {
		historyRequest = app.historyResult
	}
	historyOffset := app.historyOffset
	historyCount := max(len(app.history), gitrepo.DefaultHistoryPageSize)
	if historyRequest != app.historyResult {
		historyOffset, historyCount = 0, gitrepo.DefaultHistoryPageSize
	}
	conflict, conflictEdit := app.conflict, app.conflictEdit
	conflictBase, conflictBlocks := app.conflictBase, app.conflictBlocks
	dirty := app.conflictDirty()
	blockedAI, blockedToken := app.ai, ""
	if blockedAI != nil && blockedAI.tooLarge {
		blockedToken = blockedAI.token
	}
	app.runTask(label, operation == nil, func(ctx context.Context) (func(), error) {
		var operationErr error
		if operation != nil {
			operationErr = operation(ctx, path)
		}
		readStarted := time.Now()
		result, refreshErr := app.readRepository(ctx, path, false)
		var refreshedAIToken string
		if refreshErr == nil && blockedToken != "" {
			if repo, err := app.service.manager.Get(path); err == nil {
				refreshedAIToken, _ = repo.CommitToken(ctx)
			}
		}
		var history []gitrepo.Commit
		var historySnapshot *gitrepo.HistorySnapshot
		historyMore := false
		if refreshErr == nil && historyScreen {
			var page gitrepo.HistoryPage
			page, refreshErr = app.readHistoryRange(ctx, path, historyRequest, historyOffset, historyCount)
			history, historySnapshot = page.Commits, page.Snapshot
			historyMore = len(history) == historyCount
		}
		var selection *nativeSelection
		if refreshErr == nil && screen == "changes" && file != "" && fileExists(result.snapshot.Files, file, staged) {
			selection, refreshErr = app.readSelection(ctx, path, file, staged, result.snapshot.Files)
		}
		var workingSelection *nativeSelection
		var headFiles []gitrepo.CommitFile
		var headDiff gitrepo.Diff
		var detailErr error
		var worktreeItems []gitrepo.Worktree
		if refreshErr == nil && screen == "worktrees" {
			worktreeItems, detailErr = app.service.Worktrees(ctx, path)
		}
		var submodules []gitrepo.Submodule
		if refreshErr == nil && screen == "submodules" {
			submodules, detailErr = app.readSubmodules(ctx, path)
		}
		var trashItems []gitrepo.DiscardBackup
		if refreshErr == nil && screen == "trash" {
			trashItems, detailErr = app.service.DiscardBackups(ctx, path, trashDays)
		}
		restoreWorking := wasWorking && refreshErr == nil && historyOffset == 0 &&
			historyRequest.query == "" && historyRequest.file == ""
		if restoreWorking {
			if len(result.snapshot.Files) > 0 {
				workingFile, workingStaged := historyWorkingFile(result.snapshot.Files, file, staged)
				workingSelection, detailErr = app.readHistoryWorkingSelection(ctx, path, workingFile, workingStaged, result.snapshot.Files)
			} else if result.snapshot.Head != "" {
				headVisible := false
				for _, commit := range history {
					headVisible = headVisible || commit.Hash == result.snapshot.Head
				}
				if !headVisible {
					var location gitrepo.HistoryLocation
					location, detailErr = app.service.LocateHistory(ctx, path, result.snapshot.Head, "", "", historyRequest.filter)
					if detailErr == nil && len(location.Commits) > 0 {
						history, historyOffset = location.Commits, location.Offset
						historySnapshot = location.Snapshot
						historyMore = len(history) == gitrepo.DefaultHistoryPageSize
					}
				}
				if detailErr == nil {
					headFiles, detailErr = app.service.CommitFiles(ctx, path, result.snapshot.Head)
				}
				if detailErr == nil && len(headFiles) > 0 {
					headDiff, detailErr = app.service.CommitFileDiff(ctx, path, result.snapshot.Head, headFiles[0].Path)
				}
			}
		}
		return func() {
			if app.ai == blockedAI && refreshedAIToken != "" && refreshedAIToken != blockedToken {
				app.stopCommitAI()
			}
			retained := -1
			preserveHistory := operation == nil || dialog != nil && dialog.preserveHistory
			if preserveHistory && historyScreen && refreshErr == nil {
				for index, commit := range history {
					if commit.Hash == app.commitHash {
						retained = index
						break
					}
				}
			}
			preserveDetails := preserveHistory && !wasWorking && historyScreen &&
				refreshErr == nil && (retained >= 0 || app.viewedRef.reference != "" && app.viewedCommit.Hash == app.commitHash)
			if result != nil {
				// 记录读取开始时间，监听随后报告的、早于该时间的变化无需再完整读取一次。
				app.noteRepositoryRead(path, readStarted)
				if preserveDetails {
					app.repository = result
					app.library = app.service.Library()
				} else {
					app.historyWorking = false
					app.adopt(result)
					if screen == "compare" && app.comparison != nil {
						app.setDiff(app.comparison.diff)
					}
				}
			}
			app.writable = refreshErr == nil
			if screen == "worktrees" && refreshErr == nil && detailErr == nil && app.worktrees != nil {
				app.worktrees.setItems(worktreeItems)
			}
			if screen == "submodules" && refreshErr == nil && detailErr == nil {
				app.submodules.items, app.submodules.refreshError = submodules, ""
			}
			if screen == "trash" && refreshErr == nil && detailErr == nil {
				app.repositoryTrash.setItems(trashItems)
			}
			if historyScreen && refreshErr == nil {
				app.history, app.historyMore = history, historyMore
				app.historySnapshot = historySnapshot
				app.historyPagePaused = false
				app.historyLoaded = true
				app.historyOffset = historyOffset
				app.historyResult = historyRequest
				if preserveDetails {
					app.historySelected = retained
				} else {
					app.viewedRef, app.viewedCommit = nativeRefKey{}, gitrepo.Commit{}
					app.commitHash, app.commitParent, app.commitFile, app.commitFiles = "", "", "", nil
					app.historySelected, app.commitSelected = -1, -1
					app.historyList, app.commitList = &ui.ListState{}, &ui.ListState{}
				}
			}
			if selection != nil {
				app.setSelection(selection)
			} else {
				app.selectedFile = ""
			}
			if restoreWorking {
				if workingSelection != nil {
					app.applyHistoryWorkingSelection(workingSelection)
				} else {
					headFile := ""
					if len(headFiles) > 0 {
						headFile = headFiles[0].Path
					}
					app.applyCommitSelection(result.snapshot.Head, headFiles, headFile)
					if detailErr == nil {
						app.setDiff(headDiff)
					}
				}
			}
			if conflict != nil && (operationErr != nil || dirty && (refreshErr != nil || selection != nil && selection.conflict != nil)) {
				// 修改分支、标签或远程配置时，仍在编辑的冲突草稿和原始校验令牌必须保留。
				app.conflict, app.conflictEdit = conflict, conflictEdit
				app.conflictBase, app.conflictBlocks = conflictBase, conflictBlocks
				app.selectedFile = file
			}
			if screen == "stash" {
				app.stashHash = ""
			}
			if dialog != nil && app.dialog == dialog {
				dialog.blocked = refreshErr != nil
				if dialog.onResult != nil {
					dialog.onResult(operationErr)
				}
				if operationErr == nil {
					if dialog.cancel != nil {
						dialog.cancel()
					}
					app.dialog = dialog.parent
					if app.dialog != nil && refreshErr != nil {
						app.dialog.problem = refreshErr.Error()
					}
				}
			}
			if completed != nil {
				completed(operationErr)
			}
		}, errors.Join(operationErr, refreshErr, detailErr)
	})
}

func fileExists(files []gitrepo.File, path string, staged bool) bool {
	for _, file := range files {
		if file.Path == path && (staged && isStaged(file) || !staged && isWorking(file)) {
			return true
		}
	}
	return false
}

func isStaged(file gitrepo.File) bool {
	return file.Index != " " && file.Index != "?" && !file.Conflict
}
func isWorking(file gitrepo.File) bool { return file.Working != " " || file.Conflict }

func (app *nativeApp) showLibrary() {
	if app.desktop != nil {
		if app.desktop.checkingQuit || app.desktop.quitting {
			return
		}
		library := app.desktop.showLibrary()
		if app.ssh != nil {
			library.remoteLibrary, library.group = true, ""
			if library.win != nil {
				library.win.Invalidate()
			}
		}
		return
	}
	app.leaveConflict(func() {
		app.cancelRead()
		app.stopCommitAI()
		app.stopRepositoryBackground()
		app.stopSSHStats()
		app.ssh = nil
		app.screen = "library"
		app.refreshRepositoryLanguages(false)
	})
}

func (app *nativeApp) commit() {
	if app.ssh != nil {
		app.commitSSH()
		return
	}
	// 与提交按钮一致，只在文件变更页可用；其他页面看不到要提交的仓库与暂存内容。
	if app.repository == nil || app.screen != "changes" || app.busy || !app.writable || app.dialog != nil {
		return
	}
	path := app.repository.snapshot.Path
	message := app.prefs.Drafts[path]
	if app.repository.snapshot.Operation.Kind != "" {
		app.problem = locales.FinishOperationFirst()
		return
	}
	if strings.TrimSpace(message) == "" {
		app.problem = locales.EnterCommitMessage()
		return
	}
	staged := false
	for _, file := range app.repository.snapshot.Files {
		if file.Conflict {
			app.problem = locales.ResolveAllConflicts()
			return
		}
		staged = staged || isStaged(file)
	}
	if !staged {
		app.problem = locales.NoStagedChanges()
		return
	}
	app.stopCommitAI()
	if app.prefs.SecretScanEnabled || app.gitFeatures(path).checks {
		app.inspectCommit(path, message)
		return
	}
	app.commitMessage(path, message, "")
}

func (app *nativeApp) commitMessage(path, message, token string) {
	app.run(locales.Committing(), func(ctx context.Context) (func(), error) {
		return app.commitResult(ctx, path, message, token)
	})
}

func (app *nativeApp) commitResult(ctx context.Context, path, message, token string) (func(), error) {
	var commitErr error
	if token == "" {
		commitErr = app.service.Commit(ctx, path, message)
	} else {
		commitErr = app.service.CommitInspected(ctx, path, message, token)
	}
	result, refreshErr := app.readRepository(ctx, path, false)
	return func() {
		if result != nil {
			app.adopt(result)
		}
		app.writable = refreshErr == nil
		if commitErr == nil {
			delete(app.largeFileAcknowledged, path)
			delete(app.prefs.Drafts, path)
			if err := app.savePreferences(); err != nil {
				app.problem = locales.CommitSavedDraftFailed(err.Error())
			}
		}
	}, errors.Join(commitErr, refreshErr)
}

func (app *nativeApp) conflictDirty() bool {
	return app.conflict != nil && app.conflictEdit.Buffer != nil && app.conflictDraft() != app.conflict.Result
}

func (app *nativeApp) conflictDraft() string {
	return conflictBufferText(app.conflictEdit.Buffer)
}

func conflictBufferText(buffer *editor.Buffer) string {
	if buffer == nil {
		return ""
	}
	var text strings.Builder
	_, _ = buffer.WriteTo(&text)
	return text.String()
}

func (app *nativeApp) leaveConflict(action func()) {
	if app.busy {
		return
	}
	if app.conflictDirty() {
		app.confirm(locales.DiscardConflictTitle(), locales.DiscardConflictDetail(), locales.DiscardConflictEdits(), func() {
			app.cancelRead()
			app.clearDiff()
			action()
		})
	} else {
		app.cancelRead()
		action()
	}
}

func (app *nativeApp) closeBlockReason() string {
	if app.aiEditor != nil && app.aiEditor.keySaving {
		return locales.SavingApiKey()
	}
	if !app.busy || app.readOnlyBusy {
		return ""
	}
	if app.status != "" {
		return app.status + "\n" + locales.OperationBusyDetail()
	}
	return locales.OperationBusyDetail()
}

func (app *nativeApp) prepareClose() bool {
	if reason := app.closeBlockReason(); reason != "" {
		_, _ = app.closeMessage(mygo.MessageOptions{
			Parent: app.win, Message: locales.OperationBusyTitle(), Detail: reason,
			Buttons: []string{locales.Ok()},
		})
		return false
	}
	if app.conflictDirty() {
		result, err := app.closeMessage(mygo.MessageOptions{
			Parent: app.win, Type: mygo.MessageWarning, Message: locales.QuitWithConflictTitle(),
			Detail:  locales.QuitWithConflictDetail(),
			Buttons: []string{locales.Cancel(), locales.DiscardAndQuit()}, CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil || result.Button != 1 {
			return false
		}
	}
	if app.aiEditor != nil && app.aiEditor.key != "" {
		result, err := app.closeMessage(mygo.MessageOptions{
			Parent: app.win, Type: mygo.MessageWarning, Message: locales.DiscardUnsavedTitle(),
			Detail: locales.DiscardApiKey(), Buttons: []string{locales.Cancel(), locales.DiscardAndQuit()},
			CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil || result.Button != 1 {
			return false
		}
	}
	if app.identityEditor != nil && app.identityEditor.dirty() {
		result, err := app.closeMessage(mygo.MessageOptions{
			Parent: app.win, Type: mygo.MessageWarning, Message: locales.DiscardUnsavedTitle(),
			Detail: locales.DiscardIdentityDetail(), Buttons: []string{locales.Cancel(), locales.DiscardAndQuit()},
			CancelButton: 0, DestructiveButtons: []int{1},
		})
		if err != nil || result.Button != 1 {
			return false
		}
	}
	for dialog := app.dialog; dialog != nil; dialog = dialog.parent {
		if dialog.unsavedDetail == nil {
			continue
		}
		if detail := dialog.unsavedDetail(); detail != "" {
			result, err := app.closeMessage(mygo.MessageOptions{
				Parent: app.win, Type: mygo.MessageWarning, Message: locales.DiscardUnsavedTitle(),
				Detail: detail, Buttons: []string{locales.Cancel(), locales.DiscardAndQuit()},
				CancelButton: 0, DestructiveButtons: []int{1},
			})
			if err != nil || result.Button != 1 {
				return false
			}
		}
	}
	if err := app.savePreferences(); err != nil {
		_, _ = app.closeMessage(mygo.MessageOptions{
			Parent: app.win, Type: mygo.MessageWarning, Message: locales.SaveStateFailed(),
			Detail: err.Error(), Buttons: []string{locales.Ok()},
		})
		return false
	}
	return true
}
