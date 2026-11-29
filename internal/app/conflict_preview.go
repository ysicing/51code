// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"sort"
	"strings"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type conflictPreviewAnchor struct {
	oldLine, newLine, unifiedLine int
	oldEnd, newEnd, unifiedEnd    int
}

type nativeConflictPreview struct {
	split        editor.DiffState
	unified      nativeUnifiedDiff
	anchors      []conflictPreviewAnchor
	ours, theirs string
	layout       editor.DiffLayout
	shown        bool
	pending      int
	offset       float64
	fraction     float64
	selected     int
	caret        nativeDiffBoundary
}

func newConflictPreview(diff gitrepo.Diff) *nativeConflictPreview {
	source := diff.New
	if diff.ConflictMarkerSize <= 0 || source == nil || !source.Present || source.Binary || source.Unsupported || source.Truncated {
		return nil
	}
	text := strings.ReplaceAll(strings.ReplaceAll(source.Text, "\r\n", "\n"), "\r", "\n")
	blocks := parseConflictBlocks(text, diff.ConflictMarkerSize)
	if len(blocks) == 0 {
		return nil
	}
	preview := &nativeConflictPreview{}
	var oursText, theirsText strings.Builder
	hunk := editor.PatchHunk{OldStart: 1, NewStart: 1}
	appendLines := func(prefix string, content string) {
		if prefix != "+" {
			oursText.WriteString(content)
		}
		if prefix != "-" {
			theirsText.WriteString(content)
		}
		for content != "" {
			var line string
			var terminated bool
			line, content, terminated = strings.Cut(content, "\n")
			hunk.Lines = append(hunk.Lines, prefix+line)
			if prefix != "+" {
				hunk.OldLines++
			}
			if prefix != "-" {
				hunk.NewLines++
			}
			if !terminated {
				hunk.Lines = append(hunk.Lines, `\ No newline at end of file`)
			}
		}
	}
	// 公共行取自工作区，保留手工编辑；两侧的冲突片段直接取自同一块，
	// 不靠文本搜索配对，也不把 diff3 的基础版本混入任一侧。
	last := 0
	for index, block := range blocks {
		appendLines(" ", text[last:block.start])
		raw := text[block.start:block.end]
		anchor := conflictPreviewAnchor{oldLine: hunk.OldLines, newLine: hunk.NewLines, unifiedLine: len(hunk.Lines)}
		ours := strings.TrimSpace(raw[diff.ConflictMarkerSize:block.oursStart])
		theirs := strings.TrimSpace(raw[block.theirsEnd+diff.ConflictMarkerSize:])
		if index == 0 {
			preview.ours, preview.theirs = ours, theirs
		} else {
			if preview.ours != ours {
				preview.ours = ""
			}
			if preview.theirs != theirs {
				preview.theirs = ""
			}
		}
		appendLines("-", raw[block.oursStart:block.oursEnd])
		appendLines("+", raw[block.theirsStart:block.theirsEnd])
		anchor.oldEnd, anchor.newEnd, anchor.unifiedEnd = hunk.OldLines, hunk.NewLines, len(hunk.Lines)
		preview.anchors = append(preview.anchors, anchor)
		last = block.end
	}
	appendLines(" ", text[last:])
	if hunk.OldLines == 0 {
		hunk.OldStart = 0
	}
	if hunk.NewLines == 0 {
		hunk.NewStart = 0
	}
	patch := editor.FilePatch{OldName: source.Path, NewName: source.Path, Hunks: []editor.PatchHunk{hunk}}
	preview.split = editor.DiffState{Layout: editor.DiffSplit, ExpandUnchanged: true, Indicators: editor.DiffNoIndicators}
	if err := preview.split.SetPatchFiles(patch, oursText.String(), theirsText.String()); err != nil {
		return nil
	}
	preview.unified = nativeUnifiedDiff{patch: patch, conflictSides: true}
	return preview
}

func (p *nativeConflictPreview) top(index int) float64 {
	anchor := p.anchors[index]
	if p.layout == editor.DiffSplit {
		if anchor.oldLine < anchor.oldEnd {
			return p.split.LineTop(editor.DiffOld, anchor.oldLine)
		}
		return p.split.LineTop(editor.DiffNew, anchor.newLine)
	}
	return p.unified.state.LineTop(anchor.unifiedLine)
}

func (p *nativeConflictPreview) viewport() (float64, float64) {
	if p.layout == editor.DiffSplit {
		return p.split.ScrollY(), p.split.ViewportHeight()
	}
	return p.unified.state.ScrollY(), p.unified.state.ViewportHeight()
}

func (p *nativeConflictPreview) bottom(index int) float64 {
	anchor := p.anchors[index]
	if p.layout == editor.DiffSplit {
		return max(p.split.LineTop(editor.DiffOld, anchor.oldEnd), p.split.LineTop(editor.DiffNew, anchor.newEnd))
	}
	return p.unified.state.LineTop(anchor.unifiedEnd)
}

func (p *nativeConflictPreview) visibleBlock() int {
	if p.pending > 0 {
		return p.pending - 1
	}
	scroll, height := p.viewport()
	caret := p.position()
	if p.caret != caret {
		p.caret = caret
		// 光标移入可见的冲突时，以用户点选的块为准；滚出视口后按阅读位置定位。
		line := caret.cursor.Line
		rowRange := func(index int) (int, int) {
			anchor := p.anchors[index]
			if caret.layout == editor.DiffUnified {
				return anchor.unifiedLine, anchor.unifiedEnd
			}
			if caret.side == editor.DiffOld {
				return anchor.oldLine, anchor.oldEnd
			}
			return anchor.newLine, anchor.newEnd
		}
		index := sort.Search(len(p.anchors), func(index int) bool {
			_, end := rowRange(index)
			return end > line
		})
		p.selected = 0
		if index < len(p.anchors) {
			if first, _ := rowRange(index); first <= line {
				p.selected = index + 1
			}
		}
	}
	if p.selected > 0 {
		index := p.selected - 1
		if p.top(index) < scroll+height && p.bottom(index) > scroll {
			return index
		}
	}
	center := scroll + height/2
	next := sort.Search(len(p.anchors), func(index int) bool { return p.top(index) >= center })
	if next > 0 && (next == len(p.anchors) || center-p.bottom(next-1) <= p.top(next)-center) {
		return next - 1
	}
	return next
}

func (p *nativeConflictPreview) position() nativeDiffBoundary {
	if p.layout == editor.DiffSplit {
		return nativeDiffBoundary{cursor: p.split.CursorPos(), side: p.split.ActiveSide(), layout: p.layout}
	}
	return nativeDiffBoundary{cursor: p.unified.state.CursorPos(), layout: p.layout}
}

func (app *nativeApp) canOpenConflictPreviewEditor() bool {
	return app.diff.ConflictMarkerSize > 0 && app.screen == "history" && app.historyWorking && app.repository != nil
}

func (app *nativeApp) conflictEditorButton(c *ui.Context) {
	ui.Button(c, locales.OpenConflictEditor()).Disabled(app.busy || !app.writable || app.readTask != nil).OnClick(func() {
		preview, source := app.conflictPreview, app.diff.New
		index := 0
		if preview != nil {
			index = preview.visibleBlock()
		}
		app.openHistoryWorkingChanges()
		if index > 0 && app.readTask != nil {
			app.readTask.onSuccess = func() {
				if app.conflict == nil || app.conflict.Result != source.Text {
					return
				}
				app.syncConflictPreview()
				if index < len(app.conflictBlocks.blocks) {
					app.conflictBlocks.index = index
					app.revealConflictBlock()
				}
			}
		}
	})
}

func (p *nativeConflictPreview) view(c *ui.Context, app *nativeApp) {
	ui.Row(c).FillWidth().Gap(8).Padding(8, 12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, app.selectedFile).Bold().Grow(1).MinWidth(0).SingleLine().Selectable().Tooltip(app.selectedFile)
		app.diffLayoutControl(c)
		if app.canOpenConflictPreviewEditor() {
			app.conflictEditorButton(c)
		}
	})
	ui.Divider(c)
	app.diffBoundaryNotice(c)
	layout := app.diffLayout()
	switch {
	case !p.shown:
		if p.pending == 0 {
			p.pending, p.offset = 1, 40
		}
	case layout != p.layout:
		index := p.visibleBlock()
		scroll, height := p.viewport()
		top := p.top(index)
		p.pending, p.offset = index+1, min(max(0, height-20), max(0, top-scroll))
		p.fraction = min(1, max(0, scroll-top)/max(1, p.bottom(index)-top))
	}
	changed := !p.shown || layout != p.layout
	p.layout, p.shown = layout, true
	if layout == editor.DiffSplit {
		percent := p.split.SplitPercent
		if percent == 0 {
			percent = 50
		}
		ui.Row(c).FillWidth().Children(func() {
			for index, name := range []string{locales.ConflictCurrentSide(), locales.ConflictIncomingSide()} {
				ref := [2]string{p.ours, p.theirs}[index]
				if ref != "" {
					name += " · " + ref
				}
				ui.Text(c, name).WidthPercent([2]float32{percent, 100 - percent}[index]).MinWidth(0).SingleLine().Padding(4, 10).FontSize(12).Tooltip(name)
			}
		})
		theme := editor.DefaultTheme(c.Theme())
		theme.Added, theme.Deleted = c.Theme().Accent, c.Theme().Success
		p.split.Theme, p.split.Wrap = theme, app.prefs.Wrap
		editor.DiffView(c, &p.split).Grow(1).FillWidth().MinHeight(0)
	} else {
		p.unified.view(c, app.selectedFile, app.prefs.Wrap, false).Grow(1).FillWidth().MinHeight(0)
	}
	// 等新布局取得真实行高后，再按同一冲突块恢复位置，折行也能对齐。
	if changed {
		c.AnimationFrame()
	} else if p.pending > 0 {
		index := p.pending - 1
		top := p.top(index)
		y := max(0, top-p.offset+p.fraction*(p.bottom(index)-top))
		if layout == editor.DiffSplit {
			p.split.SetScrollY(y)
		} else {
			p.unified.state.SetScrollY(y)
		}
		p.selected, p.pending, p.caret = p.pending, 0, p.position()
		c.AnimationFrame()
	}
}
