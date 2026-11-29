// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/internal/workspace"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
)

func (service *RepositoryService) MarkRepositoryOpened(ctx context.Context, path string) (workspace.Library, error) {
	return service.manager.MarkOpened(ctx, path)
}

func (service *RepositoryService) RelocateRepository(ctx context.Context, expected workspace.LocalRepository, path string) (workspace.Library, error) {
	return service.manager.Relocate(ctx, expected, path)
}

func (app *nativeApp) repositoryOpenFailure(path string, err error) (func(), error) {
	missing := errors.Is(err, gitrepo.ErrWorktreeAbsent)
	if !missing && !errors.Is(err, gitrepo.ErrNotWorktree) {
		return nil, err
	}
	return func() {
		if app.screen != "library" || app.dialog != nil ||
			!slices.ContainsFunc(app.service.Library().Repositories, func(entry workspace.LocalRepository) bool { return entry.Path == path }) {
			app.problem = err.Error()
			app.showProblemDetails(app.problem)
			return
		}
		title := locales.RepositoryNotWorktree()
		if missing {
			title = locales.RepositoryDirectoryMissing()
		}
		app.dialog = &nativeDialog{
			title: title, subject: path, detail: locales.KeepDiskFiles(),
			action: locales.RemoveFromListMenu(), dismiss: locales.Close(), confirmation: true, danger: true, width: 480,
			submit: func(_ *nativeDialog) {
				app.libraryChange(locales.RemovingRecord(), func(context.Context) (workspace.Library, error) {
					return app.service.RemoveRepository(path)
				})
			},
		}
	}, nil
}

func (app *nativeApp) libraryOrderMenu(menu *ui.Menu) {
	for _, choice := range []struct{ value, label string }{
		{"", locales.RepositoryOrderDefault()},
		{"recent", locales.RepositoryOrderRecent()},
	} {
		selected := app.prefs.LibraryOrder == choice.value || choice.value == "" && app.prefs.LibraryOrder != "recent"
		if menu.Item(choice.label).Radio(selected).Chosen() && !selected {
			previous := app.prefs.LibraryOrder
			app.prefs.LibraryOrder = choice.value
			if err := app.savePreferences(); err != nil {
				app.prefs.LibraryOrder = previous
				app.problem = locales.SaveSettingsError(err.Error())
			}
		}
	}
}

func (app *nativeApp) editRepositoryTagsMenu(menu *ui.Menu, name, subject string, ssh bool, tags []string, save func([]string) (workspace.Library, error)) {
	if !menu.Item(locales.EditRepositoryTags()).Disabled(app.busy || app.closed || app.dialog != nil).Chosen() {
		return
	}
	draft := slices.Clone(tags)
	var input string
	pendingTag := func() string {
		tag := strings.TrimSpace(input)
		if slices.Contains(draft, tag) {
			return ""
		}
		return tag
	}
	addTag := func() {
		if tag := pendingTag(); tag != "" {
			draft = append(draft, tag)
		}
		input = ""
	}
	effectiveTags := func() []string {
		if tag := pendingTag(); tag != "" {
			return append(slices.Clone(draft), tag)
		}
		return draft
	}
	changed := func() bool { return !slices.Equal(effectiveTags(), tags) }
	dialog := &nativeDialog{
		title: locales.EditRepositoryTags(), subject: subject, action: locales.Save(), closeLabel: locales.Close(),
		width: 440, canSubmit: changed,
		subjectView: func(c *ui.Context) {
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Text(c, name).FontSize(18).Bold().SingleLine().FillWidth().Tooltip(name)
				address := ui.Text(c, subject).FontSize(12).TextColor(c.Theme().TextMuted).
					SingleLine().FillWidth().Tooltip(subject)
				if ssh {
					address.TruncateMiddle()
				} else {
					address.TruncateStart()
				}
			})
		},
		submit: func(_ *nativeDialog) {
			next := slices.Clone(effectiveTags())
			app.libraryChange(locales.SavingRepositoryTags(), func(context.Context) (workspace.Library, error) {
				return save(next)
			})
		},
	}
	dialog.body = func(c *ui.Context) {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				label := locales.NewRepositoryTag()
				ui.TextInput(c, &input).Label(label).Placeholder(label).AutoFocus().Grow(1).MinWidth(0).OnSubmit(addTag)
				ui.Button(c, locales.Add()).Disabled(pendingTag() == "").OnClick(addTag)
			})
			if len(draft) > 0 {
				ui.Scroll(c).FillWidth().MaxHeight(176).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
						for index, tag := range draft {
							ui.Row(c).Key(tag).MaxWidth(280).Height(26).Padding(0, 3, 0, 9).Gap(3).
								Radius(13).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
								ui.Text(c, tag).FontSize(12).SingleLine().MinWidth(0).Shrink(1).Tooltip(tag)
								iconButton(c, locales.RemoveRepositoryTag(tag), nativeIcons["close"]).
									Size(20, 20).Padding(2).Radius(10).Shrink(0).FocusRingOffset(-1).OnClick(func() {
									draft = slices.Delete(draft, index, index+1)
								})
							})
						}
					})
				})
			}
		})
	}
	dialog.unsavedDetail = func() string {
		if changed() {
			return locales.DiscardRepositoryTagsDraft()
		}
		return ""
	}
	dialog.onClose = func() {
		if detail := dialog.unsavedDetail(); detail != "" {
			app.confirm(locales.DiscardUnsavedTitle(), detail, locales.DiscardEdits(), func() {})
			app.dialog.parent = dialog
			return
		}
		app.dialog = nil
	}
	app.dialog = dialog
}

func repositoryMatches(terms, tags []string, fields ...string) bool {
	if len(terms) == 0 {
		return true
	}
	searchable := strings.ToLower(strings.Join(fields, "\n") + "\n" + strings.Join(tags, "\n"))
	for _, term := range terms {
		if !strings.Contains(searchable, term) {
			return false
		}
	}
	return true
}

func (app *nativeApp) repositoryTitle(c *ui.Context, name string, tags []string, accessory string) {
	const (
		nameSize = 14
		gap      = 6
	)
	row := ui.Row(c).FillWidth().MinWidth(0).Gap(gap).AlignItems(ui.Center)
	row.Children(func() {
		ui.Text(c, name).FontSize(nameSize).Bold().SingleLine().MinWidth(0).Shrink(1).Tooltip(name)
		if len(tags) == 0 {
			return
		}
		type measurement struct {
			width, window, sidebar float32
			accessory              string
		}
		previous := ui.Local(row, "tag-layout", func() measurement { return measurement{width: -1} })
		window, _ := c.Size()
		width := row.LayoutBounds().W
		current := measurement{width, window, app.prefs.Sidebar, accessory}
		if *previous != current {
			*previous = current
			c.AnimationFrame()
		}
		nameWidth, _ := c.MeasureText(0, ui.Span{Text: name, Size: nameSize, Weight: 700})
		available := width - float32(math.Ceil(float64(nameWidth)))
		badgeWidth := func(label string) float32 {
			textWidth, _ := c.MeasureText(0, ui.Span{Text: label, Size: c.Theme().FontSize - 2})
			return gap + float32(math.Ceil(float64(textWidth+2*c.Theme().Space(1.5))))
		}
		visible, used := 0, float32(0)
		for index, tag := range tags {
			used += badgeWidth(tag)
			remaining := len(tags) - index - 1
			required := used
			if remaining > 0 {
				required += badgeWidth(fmt.Sprintf("+%d", remaining))
			}
			if required <= available {
				visible = index + 1
			}
			if used > available {
				break
			}
		}
		for _, tag := range tags[:visible] {
			ui.Badge(c, tag).Tooltip(tag)
		}
		if hidden := len(tags) - visible; hidden > 0 {
			ui.Badge(c, fmt.Sprintf("+%d", hidden)).Tooltip(strings.Join(tags, "\n"))
		}
	})
}

func (app *nativeApp) libraryRelocationBlocked(paths ...string) bool {
	for _, path := range paths {
		if app.desktop != nil {
			if window := app.desktop.repositories[path]; window != nil && !window.closed {
				return true
			}
			if request := app.desktop.opening[path]; request != nil {
				if !request.source.closed {
					return true
				}
				select {
				case <-request.done:
				default:
					return true
				}
			}
		} else if app.repository != nil && app.screen != "library" && app.repository.snapshot.Path == path {
			return true
		}
	}
	return false
}

func moveLibraryPreference[Value any](values map[string]Value, oldPath, newPath string) (map[string]Value, error) {
	value, exists := values[oldPath]
	if !exists {
		return values, nil
	}
	if _, exists := values[newPath]; exists {
		return nil, errors.New(locales.RepositoryRelocationConflict())
	}
	next := maps.Clone(values)
	next[newPath] = value
	delete(next, oldPath)
	return next, nil
}

func relocatedLibraryPreferences(previous nativePreferences, oldPath, newPath string) (nativePreferences, error) {
	next := previous
	var err error
	if next.Drafts, err = moveLibraryPreference(previous.Drafts, oldPath, newPath); err != nil {
		return previous, err
	}
	if next.RepositoryGit, err = moveLibraryPreference(previous.RepositoryGit, oldPath, newPath); err != nil {
		return previous, err
	}
	if next.RepositoryAI, err = moveLibraryPreference(previous.RepositoryAI, oldPath, newPath); err != nil {
		return previous, err
	}
	if previous.LastRepository == oldPath {
		next.LastRepository = newPath
	}
	return next, nil
}

func restoreLibraryPreferencePaths[Value any](current, previous map[string]Value, paths ...string) map[string]Value {
	next := maps.Clone(current)
	for _, path := range paths {
		if value, exists := previous[path]; exists {
			if next == nil {
				next = make(map[string]Value)
			}
			next[path] = value
		} else {
			delete(next, path)
		}
	}
	return next
}

func (app *nativeApp) restoreLibraryRelocationPreferences(previous nativePreferences, oldPath, newPath string) error {
	// 只恢复这两个路径，避免回滚时覆盖其他窗口刚保存的草稿或应用设置。
	app.prefs.Drafts = restoreLibraryPreferencePaths(app.prefs.Drafts, previous.Drafts, oldPath, newPath)
	app.prefs.RepositoryGit = restoreLibraryPreferencePaths(app.prefs.RepositoryGit, previous.RepositoryGit, oldPath, newPath)
	app.prefs.RepositoryAI = restoreLibraryPreferencePaths(app.prefs.RepositoryAI, previous.RepositoryAI, oldPath, newPath)
	if app.prefs.LastRepository == newPath {
		app.prefs.LastRepository = previous.LastRepository
	}
	return app.savePreferences()
}

func (app *nativeApp) chooseRelocateRepository(entry workspace.LocalRepository) {
	if app.busy || app.closed || app.dialog != nil {
		return
	}
	if app.libraryRelocationBlocked(entry.Path) {
		app.problem = locales.RepositoryRelocationOpen()
		return
	}
	paths, err := app.chooseDirectories(locales.RelocateRepository(), locales.RelocateRepository(), false)
	if err != nil {
		app.problem = err.Error()
		return
	}
	if len(paths) == 0 {
		return
	}
	app.runTask(locales.RelocatingRepository(), true, func(ctx context.Context) (func(), error) {
		repository, err := gitrepo.Open(ctx, paths[0])
		if err != nil {
			return nil, err
		}
		return func() { app.relocateLibraryRepository(entry, repository.Path) }, nil
	})
}

func (app *nativeApp) relocateLibraryRepository(entry workspace.LocalRepository, path string) {
	if app.busy || app.closed || app.dialog != nil || app.desktop != nil && (app.desktop.checkingQuit || app.desktop.quitting) {
		return
	}
	if path == entry.Path {
		return
	}
	if app.libraryRelocationBlocked(entry.Path, path) {
		app.problem = locales.RepositoryRelocationOpen()
		return
	}
	previous := *app.prefs
	next, err := relocatedLibraryPreferences(previous, entry.Path, path)
	if err != nil {
		app.problem = err.Error()
		return
	}
	*app.prefs = next
	// 先保存偏好，失败时不修改仓库库；库提交失败再恢复这些路径的映射。
	if err := app.savePreferences(); err != nil {
		*app.prefs = previous
		app.problem = locales.SaveSettingsError(err.Error())
		return
	}
	done := make(chan struct{})
	reservation := &nativeRepositoryOpening{source: app, done: done}
	if app.desktop != nil {
		// 复用打开请求的占位规则，让其他窗口在提交期间不能打开旧路径或新路径。
		for _, reserved := range []string{entry.Path, path} {
			app.desktop.opening[reserved] = reservation
		}
	}
	app.run(locales.RelocatingRepository(), func(ctx context.Context) (func(), error) {
		defer close(done)
		library, err := app.service.RelocateRepository(ctx, entry, path)
		return func() {
			if app.desktop != nil {
				for _, reserved := range []string{entry.Path, path} {
					if app.desktop.opening[reserved] == reservation {
						delete(app.desktop.opening, reserved)
					}
				}
			}
			if err != nil {
				if restoreErr := app.restoreLibraryRelocationPreferences(previous, entry.Path, path); restoreErr != nil {
					err = fmt.Errorf("%w\n%s", err, locales.SaveSettingsError(restoreErr.Error()))
				}
				app.problem = err.Error()
				if !errors.Is(err, context.Canceled) {
					app.showProblemDetails(app.problem)
				}
				return
			}
			app.library = library
			if app.desktop == nil && app.repository != nil && app.repository.snapshot.Path == entry.Path {
				app.repository = nil
			}
		}, nil
	})
}
