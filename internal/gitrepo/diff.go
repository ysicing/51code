// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package gitrepo

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

type Diff struct {
	ConflictMarkerSize int          `json:"-"`
	Text               string       `json:"text"`
	Binary             bool         `json:"binary"`
	Generated          bool         `json:"-"`
	Truncated          bool         `json:"truncated"`
	Old                *FileContent `json:"old,omitempty"`
	New                *FileContent `json:"new,omitempty"`
}

func (repo *Repository) Diff(ctx context.Context, path string, staged bool) (Diff, error) {
	if err := validPath(path); err != nil {
		return Diff{}, err
	}
	if err := repo.lockHistory(ctx); err != nil {
		return Diff{}, err
	}
	defer repo.mu.Unlock()
	files, err := repo.pathFiles(ctx, []string{path})
	if err != nil {
		return Diff{}, err
	}
	var selected *File
	for _, file := range files {
		if file.Path == path {
			selected = &file
			break
		}
	}
	if selected == nil {
		return Diff{}, errors.New("文件状态已改变，请刷新")
	}
	if !staged && selected.Index == "?" {
		diff, err := repo.untrackedDiff(path)
		if err != nil {
			return Diff{}, err
		}
		return repo.diffFileContents(ctx, diff, *selected, staged, "")
	}
	args := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames"}
	head := ""
	if staged || selected.Conflict {
		head, err = repo.head(ctx)
		if err != nil {
			return Diff{}, err
		}
	}
	if staged {
		args = append(args, "--cached")
	}
	// 冲突索引没有唯一的旧版本。补丁和左侧全文共用同一 HEAD 快照。
	if head != "" {
		args = append(args, head)
	}
	args = append(args, "--", path)
	if selected.OriginalPath != "" {
		args = append(args, selected.OriginalPath)
	}
	output, truncated, err := repo.gitPreview(ctx, args...)
	if err != nil {
		return Diff{}, err
	}
	diff := Diff{Text: output, Binary: strings.Contains(output, "Binary files "), Truncated: truncated}
	if !staged && selected.Conflict {
		diff.ConflictMarkerSize, err = readGitCommand(repo.git).conflictMarkerSize(ctx, path)
		if err != nil {
			return Diff{}, err
		}
	}
	return repo.diffFileContents(ctx, diff, *selected, staged, head)
}

// gitPreview 读取用于展示的单文件差异：超过输出上限时结束 Git 并返回截断到整行的部分，
// 由界面提示预览已截断，而不是整个请求失败。
func (repo *Repository) gitPreview(ctx context.Context, args ...string) (string, bool, error) {
	output, truncated, err := runCapped(ctx, repo.Path, "", 30*time.Second, outputLimit, args...)
	if truncated {
		output = trimPartialLine(output)
	}
	return output, truncated, err
}

func (repo *Repository) untrackedDiff(path string) (Diff, error) {
	root, err := os.OpenRoot(repo.Path)
	if err != nil {
		return Diff{}, err
	}
	defer root.Close()
	info, err := root.Lstat(path)
	if err != nil {
		return Diff{}, err
	}
	var content []byte
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := root.Readlink(path)
		if err != nil {
			return Diff{}, err
		}
		content = []byte(target)
	} else {
		if !info.Mode().IsRegular() {
			return Diff{}, errors.New("此文件类型不支持预览")
		}
		file, err := root.Open(path)
		if err != nil {
			return Diff{}, err
		}
		defer file.Close()
		content, err = io.ReadAll(io.LimitReader(file, (256<<10)+1))
		if err != nil {
			return Diff{}, err
		}
	}
	return untrackedPatch(path, content), nil
}

func untrackedPatch(path string, content []byte) Diff {
	truncated := len(content) > 256<<10
	if truncated {
		content = content[:256<<10]
	}
	if strings.ContainsRune(string(content), 0) || !utf8.Valid(content) {
		return Diff{Text: "二进制文件不提供文本预览", Binary: true, Truncated: truncated}
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	if len(content) == 0 {
		lines = nil
	}
	var preview strings.Builder
	target := quoteCommitDiffPath("b/" + path)
	fmt.Fprintf(&preview, "diff --git %s %s\nnew file\n--- /dev/null\n+++ %s\n@@ -0,0 +1,%d @@\n", quoteCommitDiffPath("a/"+path), target, target, len(lines))
	for _, line := range lines {
		preview.WriteString("+" + line + "\n")
	}
	if len(content) > 0 && content[len(content)-1] != '\n' && !truncated {
		preview.WriteString("\\ No newline at end of file\n")
	}
	return Diff{Text: preview.String(), Truncated: truncated}
}

func (repo *Repository) CommitDiff(ctx context.Context, hash string) (Diff, error) {
	if len(hash) != 40 && len(hash) != 64 {
		return Diff{}, errors.New("提交 ID 无效")
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return Diff{}, errors.New("提交 ID 无效")
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	output, err := repo.git(ctx, "show", "--no-show-signature", "--format=fuller", "--root", "--diff-merges=first-parent", "--stat", "--patch", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", hash, "--")
	return Diff{Text: output, Binary: strings.Contains(output, "Binary files ")}, err
}
