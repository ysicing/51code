// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/internal/workspace"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

var nativeIcons = map[string]*ui.SVG{
	"back":     nativeSymbol(`<path d="m12 5-7 7 7 7M5 12h14"/>`),
	"folder":   nativeSymbol(`<path d="M3 7V5a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/>`),
	"file":     nativeSymbol(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6M8 13h8M8 17h5"/>`),
	"branch":   nativeSymbol(`<circle cx="6" cy="5" r="3"/><circle cx="6" cy="19" r="3"/><circle cx="18" cy="5" r="3"/><path d="M6 8v8M18 8a10 10 0 0 1-12 8"/>`),
	"merge":    nativeSymbol(`<circle cx="12" cy="5" r="3"/><circle cx="6" cy="19" r="3"/><circle cx="18" cy="19" r="3"/><path d="M6 16v-1c0-4 6-2 6-7M18 16v-1c0-4-6-2-6-7"/>`),
	"history":  nativeSymbol(`<path d="M3 11a9 9 0 1 1 2.5 7M3 4v7h7M12 7v5l3 2"/>`),
	"insights": nativeSymbol(`<path d="M4 4v16h16M9 15v-3m5 3V8m5 7V5"/>`),
	"stash":    nativeSymbol(`<path d="M3 3h18v5H3ZM5 8v13h14V8M10 12h4"/>`),
	"tag":      nativeSymbol(`<path d="m20 13-7 7a2 2 0 0 1-3 0l-8-8V2h10l8 8a2 2 0 0 1 0 3Z"/><circle cx="7" cy="7" r="1"/>`),
	"cloud":    nativeSymbol(`<path d="M6 17a4 4 0 0 1-.6-8A6 6 0 0 1 17 9h1a4 4 0 0 1 0 8Z"/>`),
	"settings": nativeSymbol(`<path d="M10 3h4l.6 3 1.4.8 2.9-1 2 3.4-2.3 2v1.6l2.3 2-2 3.4-2.9-1-1.4.8L14 21h-4l-.6-3-1.4-.8-2.9 1-2-3.4 2.3-2v-1.6l-2.3-2 2-3.4 2.9 1 1.4-.8Z"/><circle cx="12" cy="12" r="3"/>`),
	"check":    nativeSymbol(`<path d="m5 12 4 4L19 6"/>`),
	"copy":     nativeSymbol(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>`),
	"close":    nativeSymbol(`<path d="m6 6 12 12M6 18 18 6"/>`),
	"search":   nativeSymbol(`<circle cx="10.5" cy="10.5" r="6.5"/><path d="m15.2 15.2 4.8 4.8"/>`),
	"chevron":  nativeSymbol(`<path d="m9 5 7 7-7 7"/>`),
	"plus":     nativeSymbol(`<path d="M12 5v14M5 12h14"/>`),
	"more":     nativeSymbol(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`),
	"refresh":  nativeSymbol(`<path d="M20 7a9 9 0 0 0-15-2L2 8m0-6v6h6M4 17a9 9 0 0 0 15 2l3-3m0 6v-6h-6"/>`),
	"fetch":    nativeSymbol(`<path d="M7 17H6a4 4 0 0 1-.6-8A6 6 0 0 1 17 9h1a4 4 0 0 1 0 8h-1M12 12v9m-3-3 3 3 3-3"/>`),
	"pull":     nativeSymbol(`<path d="M12 3v12m-5-5 5 5 5-5M4 16v5h16v-5"/>`),
	"push":     nativeSymbol(`<path d="M12 16V3m-5 5 5-5 5 5M4 16v5h16v-5"/>`),
	"feedback": nativeSymbol(`<path d="M21 11a8 8 0 0 1-8 8H7l-5 3V11a9 9 0 0 1 19 0Z"/>`),
}

func nativeSymbol(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

func iconButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	button := ui.ButtonBase(c).Label(label).Tooltip(label).Padding(6).Gap(6).Radius(c.Theme().Radius).AlignItems(ui.Center)
	if button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
	} else if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	return button.Children(func() { ui.Icon(c, icon).FontSize(16) })
}

func (app *nativeApp) feedbackButton(c *ui.Context) {
	label := locales.Feedback()
	button := ui.ButtonBase(c).Key("feedback").Label(label).Tooltip(label).
		Padding(6).Radius(c.Theme().Radius).Shrink(0).AlignItems(ui.Center)
	color := c.Theme().TextMuted
	if button.Pressed() {
		button.Background(c.Theme().SurfacePressed)
		color = c.Theme().Accent
	} else if button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
		color = c.Theme().Accent
	}
	if button.Children(func() {
		sfsymbols.Symbol(c, "bubble.left").Fallback(nativeIcons["feedback"]).Size(14).Color(color).Role(ui.RoleNone)
	}).Clicked() {
		c.OpenURLThen("https://github.com/ysicing/51code/issues/new", func(err error) {
			if err != nil {
				app.problem = locales.FeedbackOpenFailed(err.Error())
			}
		})
	}
}

func toolButton(c *ui.Context, label string, icon *ui.SVG) ui.Element {
	return ui.Button(c, "").Label(label).Children(func() {
		ui.Icon(c, icon).FontSize(16)
		ui.Text(c, label).SingleLine()
	})
}

func titlebarButton(c *ui.Context, label string, icon *ui.SVG, badge, description string) ui.Element {
	button := ui.Button(c, "").Label(label).Tooltip(label).Height(44).MinWidth(48).Padding(4, 8)
	if description != "" {
		button.Description(description).Tooltip(label + " · " + description)
	}
	return button.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
			ui.Icon(c, icon).FontSize(16)
			ui.Text(c, label).FontSize(11).SingleLine()
		})
		if badge != "" {
			ui.Text(c, badge).Absolute().Top(0).End(2).MinWidth(14).Height(14).
				Padding(0, 3).AlignItems(ui.Center).TextAlign(ui.Center).FontSize(9).FontWeight(600).SingleLine().
				Background(c.Theme().Accent).TextColor(c.Theme().AccentText).Radius(7)
		}
	})
}

func listRow(c *ui.Context, label string, selected bool) ui.Element {
	row := ui.ButtonBase(c).Label(label).FillWidth().MinWidth(0).Padding(7, 10).Gap(8).Radius(c.Theme().Radius).AlignItems(ui.Center).AccessSelected(selected)
	if selected {
		row.Background(c.Theme().Accent.Alpha(0.12))
	} else if row.Hovered() {
		row.Background(c.Theme().SurfaceHover)
	}
	return row
}

func (app *nativeApp) view(c *ui.Context) {
	switch app.prefs.Appearance {
	case appearanceLight:
		c.SetTheme(ui.LightTheme())
	case appearanceDark:
		c.SetTheme(ui.DarkTheme())
	}
	pulling := app.busy && app.remoteProgress != nil && app.remoteProgress.action == "pull"
	// 已加载的文件差异可以继续查看，仓库导航、文件变更与冲突编辑仍需等拉取及刷新结束。
	browseDiffDuringPull := pulling && app.screen == "changes" && app.conflict == nil && app.conflictPreview == nil
	ui.Column(c).Fill().Background(c.Theme().Background).Disabled(app.desktop != nil && app.desktop.checkingQuit).Children(func() {
		bar := c.TitleBar()
		ui.Row(c).Height(52).Shrink(0).Padding(0, bar.Right+12, 0, bar.Left+12).AlignItems(ui.Center).Gap(12).DragWindow().Children(func() {
			title := locales.Repository()
			if app.ssh != nil {
				title = app.ssh.title()
			}
			if app.repository != nil && app.screen != "library" {
				title = app.repository.snapshot.Name
			}
			ui.Column(c).Width(220).MinWidth(0).Shrink(1).Gap(2).Children(func() {
				ui.Text(c, title).Bold().FontSize(14).MaxLines(1).FillWidth().Tooltip(title)
				if app.ssh != nil {
					ui.Text(c, app.ssh.snapshot.Branch).SingleLine().FontSize(11).TextColor(c.Theme().TextMuted)
				}
				if app.repository != nil && app.screen != "library" {
					snapshot := app.repository.snapshot
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Icon(c, nativeIcons["branch"]).FontSize(12).TextColor(c.Theme().TextMuted)
						ui.Text(c, snapshot.Branch).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(1).MinWidth(0).Shrink(1).Tooltip(snapshot.Branch)
					})
				}
			})
			app.toolbar(c)
			ui.Toolbar(c, func() {
				if iconButton(c, locales.Settings(), nativeIcons["settings"]).Tooltip(locales.Settings() + "（" + shortcutLabel(settingsShortcut) + "）").Disabled(app.busy || app.dialog != nil).Clicked() {
					app.settingsDialog()
				}
			}).Label(locales.ApplicationActions()).Padding(0).Shrink(0)
		})
		ui.Divider(c)
		if pulling {
			app.remotePullProgressBar(c)
			ui.Divider(c)
		}
		ui.Column(c).Key("workspace").Grow(1).MinHeight(0).
			Disabled(app.busy && !browseDiffDuringPull).DimDisabled(false).Children(func() {
			ui.Split(c, &app.prefs.Sidebar, func() { app.sidebar(c) }, func() {
				ui.Column(c).Fill().MinWidth(0).Children(func() {
					switch app.screen {
					case "sshChanges", "sshHistory":
						app.sshPanel(c)
					case "insights":
						app.insightsPanel(c)
					case "library":
						app.libraryView(c)
					case "history":
						app.historyWorkspace(c)
					case "search":
						app.searchWorkspace(c)
					case "compare":
						app.comparisonWorkspace(c)
					case "files":
						app.browserWorkspace(c)
					case "worktrees":
						app.worktreePanel(c)
					case "submodules":
						app.submodulePanel(c)
					case "trash":
						app.repositoryTrashPanel(c)
					default:
						ui.Split(c, &app.prefs.Files, func() { app.repositoryPanel(c) }, func() { app.diffPanel(c) }).Grow(1).MinHeight(0).FillWidth()
					}
				})
			}).Fill().SplitReset(226)
		})
		app.problemNotice(c)
		ui.Divider(c)
		ui.Row(c).Key("status-bar").Height(34).Padding(0, 14).AlignItems(ui.Center).Gap(10).Children(func() {
			if app.busy && !pulling && app.remoteProgress != nil {
				app.remoteProgressView(c)
			} else if app.busy && !pulling {
				ui.Spinner(c).Size(14, 14)
				ui.Text(c, app.status).FontSize(12).TextColor(c.Theme().TextMuted).MinWidth(0).MaxLines(1).Shrink(1)
				if app.scanning {
					if ui.Button(c, locales.Cancel()).Clicked() {
						app.service.CancelScan()
						app.service.CancelHistory()
					}
				}
				if app.operationCancel != nil {
					if ui.Button(c, locales.Cancel()).Clicked() {
						app.operationCancel()
					}
				}
			} else if app.ssh != nil {
				label := locales.SshWorkspace()
				if !app.ssh.snapshot.SSHWritable {
					label = locales.SshReadOnlyWorkspace()
				}
				ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
				ui.Text(c, app.ssh.address()).SingleLine().MinWidth(0).Shrink(1).Selectable().Tooltip(app.ssh.address()).FontSize(12).TextColor(c.Theme().TextMuted)
				if app.readTask != nil {
					ui.Spinner(c).Size(14, 14).Label(app.readTask.label)
				}
			} else if !app.busy && app.trashUndo.id != "" {
				app.trashUndoNotice(c)
			} else if !app.busy && app.remoteProgress != nil && !app.remoteProgress.failed && app.screen != "library" {
				ui.Text(c, app.remoteProgress.successLabel()).FontSize(12).TextColor(c.Theme().Success)
			} else if app.repository != nil && app.screen != "library" {
				app.repositoryPathStatus(c, app.repository.snapshot.Path)
			} else if app.screen == "library" && app.remoteLibrary {
				ui.Text(c, locales.SshRepositoryCount(len(app.library.SSHRepositories))).FontSize(12).TextColor(c.Theme().TextMuted)
			} else if app.screen == "library" && app.group != "" {
				local, remote := app.library.GroupCounts(app.addRepositoryGroup())
				ui.Text(c, locales.LocalRepositoryCount(local)+" · "+locales.SshRepositoryCount(remote)).FontSize(12).TextColor(c.Theme().TextMuted)
			} else {
				ui.Text(c, locales.LocalRepositoryCount(len(app.library.Repositories))).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			ui.Spacer(c)
			if app.ssh != nil {
				app.ssh.hostStatus(c)
			}
			app.feedbackButton(c)
			if app.versionButton(c) {
				app.checkUpdates(c)
			}
		})
	})
	app.diffShortcuts(c)
	app.dialogView(c)
}

func (app *nativeApp) repositoryPathStatus(c *ui.Context, path string) {
	services := c.Services()
	pathMenu := func(menu *ui.Menu) {
		if menu.Item(locales.CopyFullPath()).Chosen() {
			services.WriteClipboard(path)
		}
		if menu.Item(locales.OpenInTerminal()).Disabled(app.busy || app.closed || app.dialog != nil).Chosen() {
			app.openRepositoryTerminal(path)
		}
	}
	ui.Row(c).MinWidth(0).Shrink(1).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, path).FontSize(12).TextColor(c.Theme().TextMuted).MinWidth(0).SingleLine().Shrink(1).
			Selectable().Tooltip(path).ContextMenu(pathMenu)
		iconButton(c, locales.RepositoryActions(), nativeIcons["more"]).Shrink(0).Menu(pathMenu)
	})
}

const ungroupedLibraryView = "ungrouped"

func (app *nativeApp) sidebar(c *ui.Context) {
	ui.Column(c).Fill().Background(c.Theme().Surface).Disabled(app.busy).DimDisabled(false).Children(func() {
		inLibrary := app.ssh == nil && (app.repository == nil || app.screen == "library")
		selected := "screen:" + app.screen
		if app.screen == "library" && app.remoteLibrary {
			selected = "ssh-library"
		} else if app.screen == "library" && app.group != "" {
			selected = "group:" + app.group
		}
		if app.ssh != nil && app.screen == "sshHistory" && (app.ssh.ref != "" || app.ssh.historyFile != "") {
			// 引用和文件历史由各自入口选中，提交历史入口仍可切回全部提交。
			selected = ""
		}
		if ui.Sidebar(c, &selected, func() {
			if app.ssh != nil {
				app.sshSidebar(c)
				return
			}
			if inLibrary {
				ui.SidebarItem(c, "screen:library", nativeIcons["folder"], locales.LocalRepositories())
				ui.SidebarItem(c, "ssh-library", nativeIcons["cloud"], locales.RemoteRepositories())
				ui.SidebarSection(c, locales.RepositoryGroups(), nil, func() {
					local, remote := app.library.GroupCounts("")
					count := local + remote
					ui.SidebarItem(c, "group:"+ungroupedLibraryView, nativeIcons["folder"], locales.Ungrouped()).Children(func() {
						if count > 0 {
							ui.Text(c, fmt.Sprint(count)).FontSize(11).Shrink(0)
						}
					})
					for _, group := range app.library.Groups {
						ui.Row(c).Key(group.ID).FillWidth().AlignItems(ui.Center).Children(func() {
							menu := func(menu *ui.Menu) { app.groupMenu(menu, group) }
							ui.SidebarItem(c, "group:"+group.ID, nativeIcons["folder"], group.Name).
								Grow(1).MinWidth(0).Tooltip(group.Name).Label(group.Name).ContextMenu(menu).Children(func() {
								if group.ID == app.library.DefaultGroupID {
									ui.Badge(c, locales.DefaultGroupBadge())
								}
							})
							iconButton(c, locales.ManageGroup(group.Name), nativeIcons["more"]).
								Disabled(app.busy || app.closed || app.dialog != nil).Menu(menu)
						})
					}
				})
				return
			}
			ui.Row(c).Height(30).Padding(0, 8).Gap(8).AlignItems(ui.Center).Label(locales.RepositoryWorkspace()).Children(func() {
				ui.Icon(c, nativeIcons["folder"]).FontSize(18).TextColor(c.Theme().TextMuted)
				ui.Text(c, locales.Workspace()).FontSize(12).FontWeight(500).TextColor(c.Theme().TextMuted)
			})
			ui.Column(c).FillWidth().Children(func() {
				fileChangesSidebarItem(c, "screen:changes", nil, len(app.repository.snapshot.Files)).
					Height(26).Padding(0, 8, 0, 40).FontSize(12)
				ui.SidebarItem(c, "screen:history", nil, locales.CommitHistory()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				ui.SidebarItem(c, "screen:files", nil, locales.RepositoryFiles()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				if app.prefs.SidebarItems.Insights {
					ui.SidebarItem(c, "screen:insights", nil, locales.Insights()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				}
				if app.prefs.SidebarItems.Search {
					ui.SidebarItem(c, "screen:search", nil, locales.Search()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				}
				if app.prefs.SidebarItems.Compare {
					ui.SidebarItem(c, "screen:compare", nil, locales.CompareVersions()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				}
				if app.prefs.SidebarItems.Stash {
					ui.SidebarItem(c, "screen:stash", nil, locales.Stash()).Label(locales.Stash()).
						Height(26).Padding(0, 8, 0, 40).FontSize(12).Children(func() {
						if count := len(app.repository.stashes); count > 0 {
							ui.Badge(c, fmt.Sprint(count))
						}
					})
				}
				if app.prefs.SidebarItems.Worktrees {
					ui.SidebarItem(c, "screen:worktrees", nil, locales.Worktrees()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				}
				ui.SidebarItem(c, "screen:trash", nil, locales.Trash()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				if app.prefs.SidebarItems.Submodules {
					ui.SidebarItem(c, "screen:submodules", nil, locales.Submodules()).Height(26).Padding(0, 8, 0, 40).FontSize(12)
				}
			})
			app.localBranchSidebar(c)
			app.tagSidebar(c)
			app.remoteSidebar(c)
		}).Label(locales.RepositoryNavigation()).Grow(1).MinHeight(0).FillWidth().Changed() {
			switch {
			case app.ssh != nil:
				app.switchSSH(selected)
			case selected == "ssh-library":
				app.remoteLibrary, app.group = true, ""
			case strings.HasPrefix(selected, "screen:"):
				screen := strings.TrimPrefix(selected, "screen:")
				app.leaveConflict(func() {
					app.switchWorkspace(screen)
					app.remoteLibrary = false
					app.group = ""
					if screen == "worktrees" {
						app.loadWorktrees()
					} else if screen == "submodules" {
						app.loadSubmodules()
					} else if screen == "trash" {
						app.loadRepositoryTrash()
					} else if screen == "history" && !app.historyLoaded {
						app.searchHistory(false)
					} else if (screen == "history" || screen == "search" && app.searchMode == nativeSearchCommits && app.historyLoaded) &&
						app.historyNeedsRefresh() {
						app.refresh()
					}
				})
			case strings.HasPrefix(selected, "group:"):
				app.leaveConflict(func() {
					app.screen, app.group, app.remoteLibrary = "library", strings.TrimPrefix(selected, "group:"), false
				})
			}
		}
		if inLibrary {
			ui.Toolbar(c, func() {
				if toolButton(c, locales.NewGroup(), nativeIcons["plus"]).Clicked() {
					app.groupDialog("")
				}
			}).FillWidth().Padding(8, 10).Label(locales.RepositoryGroupActions())
		} else {
			ui.Divider(c)
			ui.Column(c).FillWidth().Padding(6, 10).Children(func() {
				button := ui.ButtonBase(c).Label(locales.BackToRepositories()).FillWidth().Height(28).
					Padding(0, 8).Gap(8).AlignItems(ui.Center).Radius(5).TextColor(c.Theme().TextMuted)
				if button.Hovered() || button.Pressed() {
					button.Background(c.Theme().SurfaceHover)
				}
				button.Children(func() {
					ui.Icon(c, nativeIcons["back"]).FontSize(15)
					ui.Text(c, locales.BackToRepositories()).FontSize(12)
				})
				if button.Clicked() {
					app.showLibrary()
				}
			})
		}
	})
}

func fileChangesSidebarItem(c *ui.Context, id string, icon *ui.SVG, count int) ui.Element {
	label := locales.FileChanges()
	return ui.SidebarItem(c, id, icon, label).Label(label).Children(func() {
		if count > 0 {
			ui.Badge(c, fmt.Sprint(count))
		}
	})
}

func (app *nativeApp) toolbar(c *ui.Context) {
	disabled := app.busy || app.dialog != nil
	ui.Toolbar(c, func() {
		ui.Spacer(c)
		if app.screen == "library" {
			if app.remoteLibrary {
				ui.PrimaryButton(c, locales.ConnectSshRepository()).Disabled(disabled).OnClick(app.sshWorkspaceDialog)
			} else if !app.libraryEmpty() {
				if ui.PrimaryButton(c, locales.Add()).Disabled(disabled).Clicked() {
					app.chooseLocal()
				}
				ui.Button(c, locales.Clone()).Disabled(disabled).OnClick(app.cloneDialog)
				if ui.Button(c, locales.EnterPath()).Disabled(disabled).Clicked() {
					app.pathDialog()
				}
				if toolButton(c, locales.ScanFolders(), nativeIcons["folder"]).Disabled(disabled).Clicked() {
					app.chooseScan()
				}
				if app.group != "" {
					toolButton(c, locales.ConnectSshRepository(), nativeIcons["cloud"]).Disabled(disabled).OnClick(app.sshWorkspaceDialog)
				}
			}
		} else if app.repository != nil {
			ui.Row(c).Children(func() {
				snapshot := app.repository.snapshot
				for _, remote := range []struct {
					id, title string
					count     int
					describe  func(int) string
				}{
					{"fetch", locales.Fetch(), 0, nil},
					{"pull", locales.Pull(), snapshot.Behind, locales.BranchBehindCount},
					{"push", locales.Push(), snapshot.Ahead, locales.BranchAheadCount},
				} {
					badge, description := "", ""
					if remote.count > 0 {
						badge, description = fmt.Sprint(remote.count), remote.describe(remote.count)
					}
					if titlebarButton(c, remote.title, nativeIcons[remote.id], badge, description).Disabled(disabled || !app.writable).Clicked() {
						app.remoteAction(remote.id)
					}
				}
			})
			if titlebarButton(c, locales.Branch(), nativeIcons["branch"], "", "").Disabled(disabled || !app.writable).Clicked() {
				app.branchDialog()
			}
			if titlebarButton(c, locales.Merge(), nativeIcons["merge"], "", "").Disabled(disabled || !app.canMerge()).Clicked() {
				app.mergeDialog()
			}
			if titlebarButton(c, locales.RepositorySettings(), nativeIcons["settings"], "", "").Disabled(disabled).Clicked() {
				app.repositorySettingsDialog()
			}
			iconButton(c, locales.More(), nativeIcons["more"]).Disabled(disabled).Menu(app.repositoryActions)
		} else if app.ssh != nil {
			snapshot := app.ssh.snapshot
			if titlebarButton(c, locales.Pull(), nativeIcons["pull"], "", "").Disabled(disabled || !snapshot.SSHWritable || snapshot.Upstream == "").Clicked() {
				app.sshSyncDialog(false)
			}
			if titlebarButton(c, locales.Push(), nativeIcons["push"], "", "").Disabled(disabled || !snapshot.SSHWritable || snapshot.Detached || snapshot.Unborn).Clicked() {
				app.sshSyncDialog(true)
			}
			iconButton(c, locales.More(), nativeIcons["more"]).Disabled(disabled).Menu(func(menu *ui.Menu) {
				if menu.Item(locales.FindLostCommits()).Chosen() {
					app.lostCommitsDialog()
				}
			})
		}
		if iconButton(c, locales.Refresh(), nativeIcons["refresh"]).Disabled(disabled).Clicked() {
			app.refresh()
		}
	}).Label(locales.RepositoryActions()).Grow(1).MinWidth(0).Height(52).Padding(0)
}

func (app *nativeApp) addRepositoryGroup() string {
	switch app.group {
	case "":
		return app.library.DefaultGroupID
	case ungroupedLibraryView:
		return ""
	default:
		return app.group
	}
}

func (app *nativeApp) groupMatches(groupID string) bool {
	switch app.group {
	case "":
		return true
	case ungroupedLibraryView:
		return groupID == ""
	default:
		return groupID == app.group
	}
}

func (app *nativeApp) libraryEmpty() bool {
	if app.group == "" {
		return app.query == "" && len(app.library.Repositories) == 0
	}
	local, remote := app.library.GroupCounts(app.addRepositoryGroup())
	return app.query == "" && local+remote == 0
}

func (app *nativeApp) emptyLibraryActions(c *ui.Context) {
	ui.Column(c).Key("empty-library").Grow(1).FillWidth().Center().Gap(12).
		Disabled(app.busy || app.dialog != nil).Children(func() {
		if app.group == ungroupedLibraryView {
			ui.Text(c, locales.EmptyUngrouped()).TextColor(c.Theme().TextMuted)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.PrimaryButton(c, locales.Add()).Width(80).Height(36).OnClick(app.chooseLocal)
			ui.Button(c, locales.Clone()).Width(80).Height(36).OnClick(app.cloneDialog)
			if app.group != "" {
				ui.Button(c, locales.ConnectSshRepository()).Height(36).OnClick(app.sshWorkspaceDialog)
			}
		})
		ui.Toolbar(c, func() {
			ui.Button(c, locales.EnterPath()).TextColor(c.Theme().TextMuted).OnClick(app.pathDialog)
			ui.Button(c, locales.ScanFolders()).TextColor(c.Theme().TextMuted).OnClick(app.chooseScan)
		}).Label(locales.AddExistingRepository()).Gap(24).Padding(0)
	})
}

func (app *nativeApp) libraryView(c *ui.Context) {
	if app.remoteLibrary {
		app.sshLibraryView(c)
		return
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(22).Gap(16).Children(func() {
		if app.group == ungroupedLibraryView {
			ui.Text(c, locales.Ungrouped()).FontSize(24).Bold()
		} else {
			for _, group := range app.library.Groups {
				if group.ID == app.group {
					ui.Text(c, group.Name).FontSize(24).Bold()
					break
				}
			}
		}
		if app.libraryEmpty() {
			app.emptyLibraryActions(c)
			return
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &app.query).Search().Placeholder(locales.SearchRepositories()).Grow(1).MinWidth(0)
			ui.MenuButton(c, locales.RepositoryOrder(), app.libraryOrderMenu).
				Disabled(app.busy || app.closed || app.dialog != nil)
		})
		var entries []workspace.LocalRepository
		terms := strings.Fields(strings.ToLower(app.query))
		for _, entry := range app.library.OrderedRepositories(app.prefs.LibraryOrder) {
			if !app.groupMatches(entry.GroupID) {
				continue
			}
			if repositoryMatches(terms, entry.Tags, entry.Name, entry.Path, entry.Branch) {
				entries = append(entries, entry)
			}
		}
		remoteEntries := app.sshLibraryEntries(app.query)
		if len(entries) == 0 && len(remoteEntries) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Children(func() {
				message := locales.EmptyRepositories()
				if app.query != "" {
					message = locales.NoMatchingRepositories()
				} else if app.group != "" {
					message = locales.EmptyGroup()
				}
				ui.Text(c, message).FontSize(17).Bold()
				if app.query != "" {
					if ui.Button(c, locales.ClearSearch()).Clicked() {
						app.query = ""
					}
				}
			})
			return
		}
		width, _ := c.Size()
		showLanguage := width-app.prefs.Sidebar >= 850
		type repositoryRow struct {
			lastOpened int64
			render     func()
		}
		rows := make([]repositoryRow, 0, len(entries)+len(remoteEntries))
		for _, entry := range entries {
			rows = append(rows, repositoryRow{entry.LastOpenedAt, func() { app.localLibraryRow(c, entry, showLanguage) }})
		}
		for _, entry := range remoteEntries {
			rows = append(rows, repositoryRow{entry.LastOpenedAt, func() { app.sshLibraryRow(c, entry) }})
		}
		if app.prefs.LibraryOrder == "recent" {
			slices.SortStableFunc(rows, func(first, second repositoryRow) int {
				return cmp.Compare(second.lastOpened, first.lastOpened)
			})
		}
		ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			for _, row := range rows {
				row.render()
			}
		})
	})
}

func (app *nativeApp) localLibraryRow(c *ui.Context, entry workspace.LocalRepository, showLanguage bool) {
	var languages gitrepo.LanguageSummary
	if app.languages != nil {
		languages = app.languages.entries[entry.Path]
	}
	changes := fmt.Sprint(entry.Changes)
	unavailable := app.busy || app.closed || app.dialog != nil
	menu := func(menu *ui.Menu) { app.repositoryEntryMenu(menu, entry) }
	row := ui.Row(c).Key(entry.Path).FillWidth().Padding(4, 0).Gap(8).AlignItems(ui.Center)
	if !unavailable {
		row.ContextMenu(menu)
	}
	row.Children(func() {
		listRow(c, entry.Name, false).Description(repositoryLanguageTooltip(languages)).Grow(1).Padding(14, 12).Children(func() {
			ui.Icon(c, nativeIcons["folder"]).FontSize(24).TextColor(c.Theme().TextMuted)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				app.repositoryTitle(c, entry.Name, entry.Tags, entry.Branch+"\n"+changes)
				ui.Text(c, entry.Path).TextColor(c.Theme().TextMuted).FontSize(12).MaxLines(1).Tooltip(entry.Path)
				if entry.Problem != "" {
					ui.Text(c, entry.Problem).TextColor(c.Theme().Danger).FontSize(12).MaxLines(1).Tooltip(entry.Problem)
				}
			})
			if showLanguage {
				repositoryLanguageBadge(c, languages)
			}
			branchRow := ui.Row(c).Gap(8).MinWidth(0).AlignItems(ui.Center).Justify(ui.End)
			if showLanguage {
				branchRow.Width(144).Shrink(0)
			}
			branchRow.Children(func() {
				ui.Icon(c, nativeIcons["branch"]).TextColor(c.Theme().TextMuted)
				ui.Text(c, entry.Branch).FontSize(12).MaxLines(1).MinWidth(0).MaxWidth(96).Tooltip(entry.Branch)
				if entry.Changes > 0 {
					ui.Badge(c, changes).Shrink(0)
				}
			})
		}).OnClick(func() { app.openRepository(entry.Path) })
		iconButton(c, locales.Manage()+" "+entry.Name, nativeIcons["more"]).
			Disabled(unavailable).Menu(menu)
	})
	ui.Divider(c)
}

func (app *nativeApp) repositoryPanel(c *ui.Context) {
	ui.Column(c).Fill().MinWidth(0).Disabled(app.busy).DimDisabled(false).Children(func() {
		if app.repository == nil {
			if app.ssh != nil && app.screen == "stash" {
				app.stashPanel(c)
			}
			return
		}
		app.operationBar(c)
		switch app.screen {
		case "stash":
			app.stashPanel(c)
		default:
			app.changesPanel(c)
		}
	})
}

func (app *nativeApp) operationBar(c *ui.Context) {
	operation := app.repository.snapshot.Operation
	if operation.Kind == "" {
		return
	}
	ui.Column(c).FillWidth().Padding(12).Gap(8).Background(c.Theme().Surface).Children(func() {
		ui.Text(c, locales.OperationInProgress(operationName(operation.Kind))).Bold()
		ui.Row(c).Gap(6).Children(func() {
			conflicts := slices.ContainsFunc(app.repository.snapshot.Files, func(file gitrepo.File) bool { return file.Conflict })
			if ui.Button(c, locales.Continue()).Disabled(!app.writable || conflicts).Clicked() {
				app.operationAction("continue")
			}
			if operation.Kind != "merge" {
				if ui.Button(c, locales.Skip()).Disabled(!app.writable).Clicked() {
					app.operationAction("skip")
				}
			}
			if ui.Button(c, locales.Abort()).Disabled(!app.writable).Clicked() {
				app.operationAction("abort")
			}
		})
	})
}

func (app *nativeApp) changesPanel(c *ui.Context) {
	app.fileControls(c)
	app.changesFileSections(c)
	ui.Divider(c)
	ui.Column(c).FillWidth().Padding(12).Gap(8).Disabled(!app.changesWritable()).Children(func() {
		if state := app.ssh; state != nil {
			key := sshRepositoryKey(state.repo)
			draft := app.prefs.Drafts[key]
			if ui.TextArea(c, &draft).Bind(&app.commitInput).Label(locales.CommitMessage()).Placeholder(locales.CommitMessageHint()).Lines(3, 6).FillWidth().Changed() {
				app.prefs.Drafts[key] = draft
			}
			count := app.fileSection(true).total
			if ui.PrimaryButton(c, locales.CommitFiles(count)).FillWidth().Disabled(count == 0 || strings.TrimSpace(draft) == "" ||
				slices.ContainsFunc(state.snapshot.Files, func(file gitrepo.File) bool { return file.Conflict })).Clicked() {
				app.commit()
			}
			return
		}
		draft := app.prefs.Drafts[app.repository.snapshot.Path]
		app.commitAIHeader(c)
		if ui.TextArea(c, &draft).Bind(&app.commitInput).Label(locales.CommitMessage()).Placeholder(locales.CommitMessageHint()).Lines(3, 6).FillWidth().Changed() {
			app.prefs.Drafts[app.repository.snapshot.Path] = draft
			app.draftRevision++
		}
		app.commitAIResult(c)
		count := 0
		conflicts := false
		for _, file := range app.repository.snapshot.Files {
			if isStaged(file) {
				count++
			}
			conflicts = conflicts || file.Conflict
		}
		if ui.PrimaryButton(c, locales.CommitFiles(count)).FillWidth().Disabled(count == 0 || conflicts || app.repository.snapshot.Operation.Kind != "" || strings.TrimSpace(draft) == "").Clicked() {
			app.commit()
		}
	})
}

func (app *nativeApp) changesFileSections(c *ui.Context) {
	area := ui.Column(c).Grow(1).MinHeight(0).FillWidth()
	area.Children(func() {
		height := max(1, area.LayoutBounds().H-1)
		target := app.prefs.ChangesSplit
		if target == 0 {
			staged, working := app.changesSectionHeight(c, true), app.changesSectionHeight(c, false)
			target = 100 * min(staged, max(height/2, height-working)) / height
		}
		minimum := min(50, 100*72/height)
		target = max(minimum, min(100-minimum, target))
		// 仅在布局目标变化时同步绑定值，避免普通重绘覆盖刚拖动的位置。
		if target != app.changesSplitTarget {
			app.changesSplit, app.changesSplitTarget = target, target
			c.AnimationFrame()
		}
		app.changesSplit = max(minimum, min(100-minimum, app.changesSplit))
		if ui.SplitVerticalPercent(c, &app.changesSplit, func() {
			app.changesSection(c, true)
		}, func() {
			app.changesSection(c, false)
		}).Grow(1).MinHeight(0).FillWidth().Changed() {
			app.prefs.ChangesSplit = app.changesSplit
		}
	})
}

func (app *nativeApp) fileCollapsedNode(node *nativeFileNode) bool {
	return app.fileCollapsed[node.collapseKey]
}

func (app *nativeApp) changesSectionHeight(c *ui.Context, staged bool) float32 {
	section := app.fileSection(staged)
	if len(section.visible) == 0 {
		return 72
	}
	rows := len(section.visible)
	if app.prefs.FileTree {
		tree := section.sortedFiles(app.prefs.FileSort, app.prefs.FileDescending).fileTree(staged)
		rows, _ = app.fileTreeRows(c, tree, app.fileCollapsedNode)
	}
	height := 44 + float32(rows)*28
	if app.hasCheckedFiles(staged) {
		height += 40
	}
	return height
}

func (app *nativeApp) changesSection(c *ui.Context, staged bool) {
	label, action, selectedAction := locales.UnstagedFiles(), locales.StageAll(), locales.StageSelected()
	if staged {
		label, action, selectedAction = locales.StagedFiles(), locales.UnstageAll(), locales.UnstageSelected()
	}
	cached := app.fileSection(staged)
	sorted := cached.sortedFiles(app.prefs.FileSort, app.prefs.FileDescending)
	files, count := sorted.files, cached.actionable
	checked := app.hasCheckedFiles(staged)
	rowCount, listWidth := len(files), app.maxPathWidth(c, cached)+88
	var tree *nativeFileTree
	if app.prefs.FileTree {
		tree = sorted.fileTree(staged)
		rowCount, listWidth = app.fileTreeRows(c, tree, app.fileCollapsedNode)
	}
	if app.filesFiltered() {
		action = locales.StageFiltered(fmt.Sprint(count))
		if staged {
			action = locales.UnstageFiltered(fmt.Sprint(count))
		}
	}
	section := ui.Column(c).Key(staged).FillWidth().MinHeight(0)
	outline := *ui.Local(section, "file-outline", newNativeFileOutline)
	if len(files) == 0 {
		section.Height(72)
	} else {
		height := 44 + float32(rowCount)*28
		if checked {
			height += 40
		}
		section.Grow(1).MaxHeight(height)
	}
	section.Children(func() {
		ui.Toolbar(c, func() {
			ui.Text(c, label).FontSize(12).Bold()
			badge := fmt.Sprint(len(files))
			if app.filesFiltered() {
				badge = fmt.Sprintf("%d / %d", len(files), cached.total)
			}
			ui.Badge(c, badge)
			ui.Spacer(c)
			if staged && app.historyWorking && app.screen == "history" {
				app.diffFileFinderButton(c)
			}
			if app.ssh == nil && staged && app.prefs.SecretScanEnabled {
				ui.Button(c, locales.ScanStagedSecrets()).FontSize(12).Disabled(!app.canScanStagedSecrets()).
					OnClick(app.scanStagedSecrets)
			}
			if ui.Button(c, action).FontSize(12).Disabled(!app.changesWritable() || app.readTask != nil || count == 0).Clicked() {
				app.stageFiles(staged, true)
			}
		}).Label(locales.SectionActions(label)).FillWidth().Padding(4, 12)
		if len(files) == 0 {
			message := locales.NoUnstagedFiles()
			if staged {
				message = locales.NoStagedFiles()
			}
			if app.filesFiltered() {
				message = locales.NoMatchingFiles()
			}
			ui.Text(c, message).FontSize(12).TextColor(c.Theme().TextMuted).Padding(6, 12)
			return
		}
		if tree != nil {
			if app.diffReveal.path != "" && app.diffReveal.staged == staged {
				outline.sync(tree, app.fileCollapsed, "f:"+app.diffReveal.path)
				outline.revealFile(app.diffReveal.path, app.fileCollapsed)
				app.diffReveal = nativeDiffFile{}
				c.Invalidate()
			}
			app.changesFileTree(c, outline, tree, staged, label, listWidth)
		} else {
			state := *ui.Local(section, "flat-files", func() *ui.ListState { return &ui.ListState{} })
			if app.diffReveal.path != "" && app.diffReveal.staged == staged {
				if index := slices.IndexFunc(files, func(file gitrepo.File) bool { return file.Path == app.diffReveal.path }); index >= 0 {
					state.ScrollIntoView(index)
				}
				app.diffReveal = nativeDiffFile{}
			}
			list := ui.List(c, state, len(files)).
				ItemKey(func(index int) any { return files[index].Path }).
				Label(locales.SectionList(label)).Grow(1).MinHeight(0).FillWidth().
				Padding(0, 6, 6).RowWidth(listWidth)
			nativeFileScroll(list).
				Rows(func(row ui.ListRow) { app.changeFileRow(row.Context, files[row.Index], staged) })
		}
		if checked {
			count := len(app.checkedFiles(staged))
			ui.Toolbar(c, func() {
				if ui.Button(c, fmt.Sprintf("%s (%d)", selectedAction, count)).Label(selectedAction).
					Disabled(!app.changesWritable() || app.readTask != nil).Clicked() {
					app.stageFiles(staged, false)
				}
			}).FillWidth().Padding(4, 12).Label(locales.SectionBatchActions(label))
		}
	})
}

func (app *nativeApp) stashPanel(c *ui.Context) {
	var stashes []gitrepo.Stash
	if app.ssh != nil {
		stashes = app.ssh.stashes
	} else {
		stashes = app.repository.stashes
	}
	ui.Column(c).Padding(12).Gap(8).FillWidth().Children(func() {
		ui.Text(c, locales.Stash()).FontSize(18).Bold()
		if app.ssh == nil && ui.Button(c, locales.NewStash()).FillWidth().Disabled(!app.writable || len(app.repository.snapshot.Files) == 0 || app.repository.snapshot.Operation.Kind != "").Clicked() {
			app.stashDialog()
		}
	})
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Padding(12).Children(func() {
		if len(stashes) == 0 && app.readTask == nil {
			ui.Text(c, locales.EmptyStashes()).TextColor(c.Theme().TextMuted)
		}
		for _, stash := range stashes {
			stash := stash
			row := listRow(c, stash.Message, app.stashHash == stash.Hash).ContextMenu(func(menu *ui.Menu) {
				actionsDisabled := app.busy || !app.writable || app.readTask != nil || app.dialog != nil
				if menu.Item(locales.Apply()).Disabled(actionsDisabled).Chosen() {
					app.applyStash(stash.Hash, false)
				}
				if menu.Item(locales.ApplyAndDrop()).Disabled(actionsDisabled).Chosen() {
					app.applyStash(stash.Hash, true)
				}
				menu.Separator()
				if menu.Item(locales.Delete()).Disabled(actionsDisabled).Chosen() {
					app.dropStash(stash.Hash)
				}
			})
			if row.Children(func() {
				ui.Icon(c, nativeIcons["stash"]).TextColor(c.Theme().TextMuted)
				ui.Text(c, stash.Message).Grow(1).MinWidth(0).MaxLines(2)
			}).Clicked() && (app.stashHash != stash.Hash || app.readTask != nil || app.problem != "") {
				app.selectStash(stash.Hash)
			}
		}
	})
}

func (app *nativeApp) diffPanel(c *ui.Context) {
	app.fileDiffPanel(c)
}

func (app *nativeApp) configureDiff(state *editor.DiffState) {
	state.Wrap = app.prefs.Wrap
	state.Layout = app.diffLayout()
}

func (app *nativeApp) diffLayout() editor.DiffLayout {
	if app.prefs.DiffLayout == "split" || app.prefs.DiffLayout == "auto" && app.diffAutoSplit {
		return editor.DiffSplit
	}
	return editor.DiffUnified
}

func (app *nativeApp) patchToolbar(c *ui.Context) {
	ui.Toolbar(c, func() {
		action := locales.StageFile()
		if app.staged {
			action = locales.UnstageFile()
		}
		if ui.Button(c, action).Disabled(!app.writable).Clicked() {
			app.stageSelectedFile()
		}
		if app.diff.Generated {
			generatedDiffDisclosure(c, &app.fileViewer.generatedExpanded)
		}
		if ui.Button(c, locales.FileHistory()).Clicked() {
			app.fileHistoryAction()
		}
		app.lfsFileMenu(c)
		if !app.staged {
			if ui.Button(c, app.discardFileLabel()).Disabled(!app.writable).Clicked() {
				app.discardFile()
			}
		}
		if !app.patch.Supported || len(app.patch.Hunks) == 0 {
			return
		}
		if ui.Button(c, "‹").Label(locales.PreviousHunk()).Tooltip(locales.PreviousHunk()).Disabled(app.hunk == 0).Clicked() {
			app.hunk--
			app.goToPatchHunk()
		}
		ui.Text(c, fmt.Sprintf("%d/%d", app.hunk+1, len(app.patch.Hunks))).FontSize(12)
		if ui.Button(c, "›").Label(locales.NextHunk()).Tooltip(locales.NextHunk()).Disabled(app.hunk+1 >= len(app.patch.Hunks)).Clicked() {
			app.hunk++
			app.goToPatchHunk()
		}
		label := locales.StageHunk()
		if app.staged {
			label = locales.UnstageHunk()
		}
		if ui.Button(c, label).Disabled(!app.writable || !app.canApplyPatch()).Clicked() {
			app.applyHunk()
		}
		if ui.Button(c, locales.SelectLinesMenu()).Disabled(!app.writable || !app.canApplyPatch()).Clicked() {
			app.linesDialog()
		}
	}).Label(locales.DiffActions()).FillWidth().Padding(2, 0, 6).Disabled(app.busy)
}

func (app *nativeApp) conflictPanel(c *ui.Context) {
	conflict := app.conflict
	ui.Column(c).FillWidth().Padding(12).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			title := conflict.Path
			if app.readTask != nil {
				ui.Spinner(c).Size(14, 14)
				title = app.readTask.label
			}
			ui.Text(c, title).Bold().MinWidth(0).Grow(1).MaxLines(1)
		})
		ui.Row(c).Gap(6).Wrap().Disabled(!app.writable).Children(func() {
			if ui.Button(c, locales.UseOurs()).Clicked() {
				app.resolveConflict("ours")
			}
			if ui.Button(c, locales.UseTheirs()).Clicked() {
				app.resolveConflict("theirs")
			}
			if ui.Button(c, locales.DeleteFile()).Clicked() {
				app.resolveConflict("delete")
			}
			if ui.PrimaryButton(c, locales.SaveAndStage()).Disabled(!conflict.Editable).Clicked() {
				app.resolveConflict("result")
			}
		})
	})
	if conflict.Editable {
		app.syncConflictPreview()
		if app.conflictPreviewHeight == 0 {
			app.conflictPreviewHeight = 190
		}
		ui.SplitVertical(c, &app.conflictPreviewHeight, func() {
			ui.Row(c).Fill().Children(func() {
				for index, name := range []string{locales.BaseVersion(), locales.CurrentVersionLabel(), locales.IncomingVersion()} {
					ui.Column(c).Key(index).Grow(1).MinWidth(0).FillHeight().Children(func() {
						color := [3]ui.Color{c.Theme().TextMuted, c.Theme().Success, c.Theme().Accent}[index]
						preview := &app.conflictBase[index]
						for row := range preview.LineBackgrounds {
							preview.LineBackgrounds[row].Color = color.Alpha(0.18)
						}
						ui.Text(c, name).Bold().FontSize(12).Padding(8).TextColor(color)
						editor.View(c, preview).Grow(1).FillWidth().MinHeight(0)
					})
				}
			})
		}, func() {
			ui.Column(c).Fill().Children(func() {
				app.conflictBlockToolbar(c)
				editor.View(c, &app.conflictEdit).Grow(1).FillWidth().MinHeight(0)
			})
		}).Grow(1).MinHeight(0).FillWidth()
	} else {
		ui.Text(c, locales.NonTextConflict()).Padding(20)
	}
}
