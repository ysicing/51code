// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"slices"
	"sort"
	"strings"

	"github.com/ysicing/51code/internal/gitrepo"
	"github.com/ysicing/51code/locales"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type nativeConflictBlock struct {
	start, end             int
	oursStart, oursEnd     int
	baseStart, baseEnd     int
	theirsStart, theirsEnd int
	original               string
	incoming               bool
}

func parseConflictBlocks(text string, markerSize int) []nativeConflictBlock {
	var blocks []nativeConflictBlock
	var current nativeConflictBlock
	offset, depth := 0, 0
	ambiguous := false
	for line := range strings.SplitSeq(text, "\n") {
		start := offset
		offset = min(len(text), start+len(line)+1)
		marker := gitrepo.ConflictMarker(line, markerSize)
		if marker == '<' {
			depth++
			if depth == 1 {
				current = nativeConflictBlock{start: start, oursStart: offset - start}
				ambiguous = false
			} else {
				ambiguous = true
			}
			continue
		}
		if depth == 0 {
			continue
		}
		if marker == '>' {
			depth--
			if depth == 0 && !ambiguous && current.theirsStart != 0 {
				current.theirsEnd, current.end = start-current.start, offset
				blocks = append(blocks, current)
			}
			continue
		}
		if depth != 1 || ambiguous {
			continue
		}
		switch marker {
		case '|':
			if current.oursEnd != 0 || current.theirsStart != 0 {
				ambiguous = true
			}
			current.oursEnd = start - current.start
			current.baseStart = offset - current.start
		case '=':
			if current.theirsStart != 0 {
				ambiguous = true
			}
			if current.oursEnd == 0 {
				current.oursEnd = start - current.start
			} else {
				current.baseEnd = start - current.start
			}
			current.theirsStart = offset - current.start
		}
	}
	return blocks
}

type nativeConflictBlocks struct {
	buffer     *editor.Buffer
	version    uint64
	markerSize int
	text       string
	blocks     []nativeConflictBlock
	index      int
}

func (state *nativeConflictBlocks) sync(buffer *editor.Buffer, markerSize int) {
	if buffer == nil || state.buffer == buffer && state.version == buffer.Version() && state.markerSize == markerSize {
		return
	}
	text := buffer.String()
	blocks := parseConflictBlocks(text, markerSize)
	if state.buffer == buffer {
		unresolved := blocks
		for _, choice := range state.uneditedChoices(text) {
			index := sort.Search(len(unresolved), func(index int) bool {
				return unresolved[index].end > choice.start
			})
			if index == len(unresolved) || unresolved[index].start >= choice.end {
				blocks = append(blocks, choice)
			}
		}
		slices.SortStableFunc(blocks, func(first, second nativeConflictBlock) int {
			if first.start == second.start {
				return first.end - second.end
			}
			return first.start - second.start
		})
	}
	state.buffer, state.version, state.text, state.markerSize = buffer, buffer.Version(), text, markerSize
	state.blocks, state.index = blocks, max(0, min(state.index, len(blocks)-1))
}

func (state *nativeConflictBlocks) uneditedChoices(text string) []nativeConflictBlock {
	before, after := state.text, text
	shared := min(len(before), len(after))
	prefix, suffix := 0, 0
	for prefix < shared && before[prefix] == after[prefix] {
		prefix++
	}
	for suffix < shared && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}
	// 重复文本可能让编辑边界有歧义。只保留肯定在编辑区外的撤销记录。
	first, last := min(prefix, len(before)-suffix), max(prefix, len(before)-suffix)
	var choices []nativeConflictBlock
	for _, block := range state.blocks {
		if block.original == "" {
			continue
		}
		if before != after {
			switch {
			case block.end <= first && block.start < first:
			case block.start >= last && block.end > last:
				delta := len(after) - len(before)
				block.start, block.end = block.start+delta, block.end+delta
			default:
				continue
			}
		}
		if (block.start == 0 || after[block.start-1] == '\n') &&
			(strings.HasSuffix(block.original, "\n") || strings.HasSuffix(block.original, "\r") || block.end == len(after)) {
			choices = append(choices, block)
		}
	}
	return choices
}

func (state *nativeConflictBlocks) choose(incoming bool) {
	block := &state.blocks[state.index]
	start, end := block.oursStart, block.oursEnd
	if incoming {
		start, end = block.theirsStart, block.theirsEnd
	}
	raw := conflictBufferText(state.buffer)
	block.incoming = incoming
	block.original = strings.Clone(raw[conflictRawOffset(raw, block.start):conflictRawOffset(raw, block.end)])
	selected := raw[conflictRawOffset(raw, block.start+start):conflictRawOffset(raw, block.start+end)]
	state.replace(raw, selected)
}

func (state *nativeConflictBlocks) undo() {
	block := &state.blocks[state.index]
	text := block.original
	block.original = ""
	state.replace(conflictBufferText(state.buffer), text)
}

// conflictRawOffset 将编辑器的 LF 坐标换算到保留原始换行的文本。
func conflictRawOffset(raw string, offset int) int {
	for scanned := 0; scanned < offset; {
		next := strings.IndexByte(raw[scanned:offset], '\r')
		if next < 0 {
			break
		}
		scanned += next + 1
		if scanned < len(raw) && raw[scanned] == '\n' {
			offset++
			scanned++
		}
	}
	return offset
}

func (state *nativeConflictBlocks) replace(raw, text string) {
	block := &state.blocks[state.index]
	start, end := conflictRawOffset(raw, block.start), conflictRawOffset(raw, block.end)
	expected := raw[:start] + text + raw[end:]
	state.buffer.Edit(editor.Edit{Start: block.start, End: block.end, Text: text})
	// MyGo 的 Edit 沿用目标行的结束符。只有字节不一致时才重载缓冲区，
	// 仍保留应用维护的单块撤销记录。
	if conflictBufferText(state.buffer) != expected {
		state.buffer.Reset(expected)
	}
	delta := len(text) - strings.Count(text, "\r\n") - (block.end - block.start)
	if state.buffer.Len() != len(state.text)+delta {
		state.sync(state.buffer, state.markerSize)
		return
	}
	block.end += delta
	for index := state.index + 1; index < len(state.blocks); index++ {
		next := &state.blocks[index]
		next.start, next.end = next.start+delta, next.end+delta
	}
	state.version, state.text = state.buffer.Version(), state.buffer.String()
}

// 仅定位能在源文件中唯一匹配的整行片段，避免跳到同名函数或重复代码。
func uniqueConflictOffset(source, excerpt string) (int, bool) {
	if excerpt == "" {
		return 0, false
	}
	lines := "\n" + source + "\n"
	needle := "\n" + strings.TrimSuffix(excerpt, "\n") + "\n"
	first := strings.Index(lines, needle)
	return first, first >= 0 && !strings.Contains(lines[first+1:], needle)
}

func (app *nativeApp) revealConflictBlock() {
	state := &app.conflictBlocks
	block := state.blocks[state.index]
	app.conflictEdit.GoTo(state.buffer.Pos(block.start))
	text := state.text[block.start:block.end]
	if block.original != "" {
		text = strings.ReplaceAll(strings.ReplaceAll(block.original, "\r\n", "\n"), "\r", "\n")
	}
	for index, span := range [3][2]int{{block.baseStart, block.baseEnd}, {block.oursStart, block.oursEnd}, {block.theirsStart, block.theirsEnd}} {
		source := &app.conflictBase[index]
		source.LineBackgrounds = source.LineBackgrounds[:0]
		if span[0] == span[1] || source.Buffer == nil {
			continue
		}
		excerpt := text[span[0]:span[1]]
		if offset, ok := uniqueConflictOffset(source.Buffer.String(), excerpt); ok {
			position := source.Buffer.Pos(offset)
			source.LineBackgrounds = append(source.LineBackgrounds, editor.LineBackground{
				First: position.Line, Last: position.Line + strings.Count(strings.TrimSuffix(excerpt, "\n"), "\n"),
			})
			source.GoTo(position)
		}
	}
}

func (app *nativeApp) syncConflictPreview() {
	state := &app.conflictBlocks
	buffer := app.conflictEdit.Buffer
	if buffer == nil {
		return
	}
	firstView := state.buffer != buffer
	if !firstView && state.version == buffer.Version() {
		return
	}
	state.sync(buffer, app.conflict.MarkerSize)
	if firstView && len(state.blocks) > 0 {
		app.revealConflictBlock()
	} else {
		// 手改后片段可能已不对应原文件。清掉旧高亮，并保留用户的光标位置。
		for index := range app.conflictBase {
			app.conflictBase[index].LineBackgrounds = nil
		}
	}
}

func (app *nativeApp) conflictBlockToolbar(c *ui.Context) {
	state := &app.conflictBlocks
	backgrounds := app.conflictEdit.LineBackgrounds[:0]
	if len(state.blocks) == 0 {
		app.conflictEdit.LineBackgrounds = backgrounds
		ui.Text(c, locales.MergeResult()).Bold().FontSize(12).Padding(4, 12)
		return
	}
	block := state.blocks[state.index]
	paint := func(start, end int, color ui.Color) {
		if start < end {
			backgrounds = append(backgrounds, editor.LineBackground{
				First: state.buffer.Pos(block.start + start).Line, Last: state.buffer.Pos(block.start + end - 1).Line,
				Color: color.Alpha(0.18),
			})
		}
	}
	current, incoming := c.Theme().Success, c.Theme().Accent
	resolved := block.original != ""
	length := block.end - block.start
	if resolved {
		color := current
		if block.incoming {
			color = incoming
		}
		paint(0, length, color)
	} else {
		paint(0, block.oursEnd, current)
		theirs := block.oursEnd
		if block.baseStart != 0 {
			paint(block.oursEnd, block.baseEnd, c.Theme().TextMuted)
			theirs = block.baseEnd
		}
		paint(theirs, length, incoming)
	}
	app.conflictEdit.LineBackgrounds = backgrounds
	ui.Row(c).FillWidth().Wrap().Padding(4, 12).Gap(6).AlignItems(ui.Center).
		Disabled(app.readTask != nil).Children(func() {
		previous, next := locales.PreviousHunk(), locales.NextHunk()
		ui.Text(c, locales.MergeResult()).Bold().FontSize(12)
		ui.Button(c, "↑").Label(previous).Tooltip(previous).FontSize(12).Disabled(state.index == 0).OnClick(func() {
			state.index--
			app.revealConflictBlock()
		})
		ui.Button(c, "↓").Label(next).Tooltip(next).FontSize(12).Disabled(state.index == len(state.blocks)-1).OnClick(func() {
			state.index++
			app.revealConflictBlock()
		})
		ui.Text(c, locales.ConflictBlockPosition(state.index+1, len(state.blocks))).FontSize(11).TextColor(c.Theme().TextMuted)
		oursLabel, theirsLabel := locales.AcceptCurrentBlock(), locales.AcceptIncomingBlock()
		if resolved && block.incoming {
			theirsLabel = locales.AcceptedIncomingBlock()
		} else if resolved {
			oursLabel = locales.AcceptedCurrentBlock()
		}
		ui.Button(c, oursLabel).FontSize(12).Disabled(resolved).OnClick(func() {
			state.choose(false)
			app.conflictEdit.GoTo(state.buffer.Pos(block.start))
		})
		ui.Button(c, theirsLabel).FontSize(12).Disabled(resolved).OnClick(func() {
			state.choose(true)
			app.conflictEdit.GoTo(state.buffer.Pos(block.start))
		})
		ui.Button(c, locales.UndoConflictBlockChoice()).FontSize(12).Disabled(!resolved).OnClick(func() {
			state.undo()
			app.revealConflictBlock()
		})
	})
}
