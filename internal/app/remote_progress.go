// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"fmt"
	"time"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
)

type nativeRemoteProgress struct {
	action   string
	target   string
	progress gitrepo.RemoteProgress
	failed   bool
}

func (app *nativeApp) remoteProgressReporter(state *nativeRemoteProgress) func(gitrepo.RemoteProgress) {
	post := app.post
	var last gitrepo.RemoteProgress
	var sent time.Time
	return func(progress gitrepo.RemoteProgress) {
		now := time.Now()
		if !sent.IsZero() && (progress == last ||
			progress.Phase == last.Phase && progress.Percent != 100 && now.Sub(sent) < 100*time.Millisecond) {
			return
		}
		last, sent = progress, now
		post(func() {
			if !app.closed && app.busy && app.remoteProgress == state {
				state.progress = progress
			}
		})
	}
}

func (app *nativeApp) runRemoteSync(dialog *nativeDialog, action, label, target string, operation func(context.Context, string) error) {
	if app.repository == nil || !app.writable || app.busy || app.closed || app.dialog != dialog ||
		app.desktop != nil && (app.desktop.checkingQuit || app.desktop.quitting) {
		return
	}
	state := &nativeRemoteProgress{
		action: action, target: target,
		progress: gitrepo.RemoteProgress{Phase: gitrepo.RemotePreparing, Percent: gitrepo.RemotePercentUnknown},
	}
	post := app.post
	report := app.remoteProgressReporter(state)
	app.mutateFormResult(dialog, label, func(ctx context.Context, path string) error {
		err := operation(gitrepo.WithRemoteProgress(ctx, report), path)
		if err == nil {
			report(gitrepo.RemoteProgress{Phase: gitrepo.RemoteRefreshing, Percent: gitrepo.RemotePercentUnknown})
		}
		return err
	}, func(err error) {
		state.failed = err != nil
		if state.failed {
			return
		}
		ctx := app.ctx
		time.AfterFunc(3*time.Second, func() {
			if ctx.Err() != nil {
				return
			}
			post(func() {
				if !app.closed && app.remoteProgress == state {
					app.remoteProgress = nil
				}
			})
		})
	})
	app.remoteProgress = state
}

func (state *nativeRemoteProgress) phaseLabel() string {
	switch state.progress.Phase {
	case gitrepo.RemoteCompressing:
		return locales.RemoteCompressingObjects()
	case gitrepo.RemoteSending:
		return locales.RemoteWritingObjects()
	case gitrepo.RemoteReceiving:
		return locales.RemoteReceivingObjects()
	case gitrepo.RemoteResolving:
		return locales.RemoteResolvingDeltas()
	case gitrepo.RemoteConfirming:
		return locales.RemoteWaitingForConfirmation()
	case gitrepo.RemoteUpdating:
		return locales.RemoteUpdatingWorktree()
	case gitrepo.RemoteRefreshing:
		return locales.Refreshing()
	default:
		return locales.RemotePreparingObjects()
	}
}

func (state *nativeRemoteProgress) operationLabel(fallback string) string {
	if state.target == "" {
		return fallback
	}
	if state.action == "push" {
		return locales.RemotePushingTo(state.target)
	}
	return locales.RemotePullingFrom(state.target)
}

func (app *nativeApp) remotePullProgressBar(c *ui.Context) {
	state := app.remoteProgress
	label, phase := state.operationLabel(app.status), state.phaseLabel()
	ui.Row(c).Key("pull-progress").FillWidth().Height(38).Shrink(0).Padding(0, 16).Gap(10).
		AlignItems(ui.Center).Background(c.Theme().Accent.Alpha(0.08)).Children(func() {
		if state.progress.Percent < 0 {
			ui.Spinner(c).Size(15, 15).Label(phase)
		} else {
			ui.Icon(c, nativeIcons["pull"]).FontSize(16).TextColor(c.Theme().Accent).Shrink(0)
		}
		ui.Text(c, label).FontSize(13).Bold().MinWidth(0).SingleLine().Shrink(1).Tooltip(label)
		ui.Text(c, "·").TextColor(c.Theme().TextMuted).Shrink(0)
		ui.Text(c, phase).FontSize(13).SingleLine().Shrink(0)
		if state.progress.Percent >= 0 {
			ui.Progress(c, float64(state.progress.Percent)/100).Label(phase).Width(128).MinWidth(42).Height(5).Shrink(1)
			ui.Text(c, fmt.Sprintf("%d%%", state.progress.Percent)).FontSize(13).Bold().Shrink(0)
		}
	})
}

func (app *nativeApp) remoteProgressView(c *ui.Context) {
	state := app.remoteProgress
	phase := state.phaseLabel()
	if state.progress.Percent < 0 {
		ui.Spinner(c).Size(14, 14).Shrink(0)
	}
	text := state.operationLabel(app.status) + " · " + phase
	ui.Text(c, text).FontSize(12).TextColor(c.Theme().TextMuted).MaxLines(1).MinWidth(0).Shrink(1).Tooltip(text)
	if state.progress.Percent >= 0 {
		ui.Progress(c, float64(state.progress.Percent)/100).Label(phase).Width(96).MinWidth(32).Height(4).Shrink(1)
		ui.Text(c, fmt.Sprintf("%d%%", state.progress.Percent)).FontSize(12).Shrink(0)
	}
}

func (state *nativeRemoteProgress) successLabel() string {
	if state.action == "push" {
		return locales.RemotePushComplete()
	}
	return locales.RemotePullComplete()
}
