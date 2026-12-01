// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"time"

	"github.com/ysicing/51code/internal/gitrepo"

	"github.com/egoist/mygo"
)

func (service *RepositoryService) BrowseFiles(ctx context.Context, path, revision string) ([]string, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return nil, err
	}
	return repo.BrowseFiles(ctx, revision)
}

func (service *RepositoryService) BrowseFileContent(ctx context.Context, path, file, revision string) (*gitrepo.FileContent, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return nil, err
	}
	return repo.BrowseFileContent(ctx, file, revision)
}

func (service *RepositoryService) blameLine(ctx context.Context, path string, content *gitrepo.FileContent, line int) (gitrepo.LineBlame, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.LineBlame{}, err
	}
	return repo.BlameLine(ctx, content, line)
}

func (service *RepositoryService) SearchHistory(ctx context.Context, path, query, file string, skip, limit int, filter gitrepo.HistoryFilter, snapshot *gitrepo.HistorySnapshot) (gitrepo.HistoryPage, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.HistoryPage{}, err
	}
	service.historyMu.Lock()
	if service.cancelHistory != nil {
		service.historyMu.Unlock()
		return gitrepo.HistoryPage{}, errors.New("已有历史搜索正在进行")
	}
	ctx, cancel := context.WithCancel(ctx)
	service.cancelHistory = cancel
	service.historyMu.Unlock()
	defer func() {
		cancel()
		service.historyMu.Lock()
		service.cancelHistory = nil
		service.historyMu.Unlock()
	}()
	return repo.ReadHistoryPage(ctx, query, file, skip, limit, filter, snapshot)
}

func (service *RepositoryService) CancelHistory() {
	service.historyMu.Lock()
	defer service.historyMu.Unlock()
	if service.cancelHistory != nil {
		service.cancelHistory()
	}
}

func (service *RepositoryService) LocateHistory(ctx context.Context, path, hash, query, file string, filter gitrepo.HistoryFilter) (gitrepo.HistoryLocation, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.HistoryLocation{}, err
	}
	return repo.LocateHistory(ctx, hash, query, file, filter)
}

func (service *RepositoryService) CommitFiles(ctx context.Context, path, hash string) ([]gitrepo.CommitFile, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return nil, err
	}
	return repo.CommitFiles(ctx, hash)
}

func (service *RepositoryService) CommitFileDiff(ctx context.Context, path, hash, file string) (gitrepo.Diff, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.Diff{}, err
	}
	return repo.CommitFileDiff(ctx, hash, file)
}

func (service *RepositoryService) InsightsSource(ctx context.Context, path, ref string) (gitrepo.InsightsSourceInfo, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.InsightsSourceInfo{}, err
	}
	return repo.InsightsSource(ctx, ref)
}

func (service *RepositoryService) Insights(ctx context.Context, path string, source gitrepo.InsightsSourceInfo, from, until time.Time) (gitrepo.RepositoryInsights, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.RepositoryInsights{}, err
	}
	return repo.Insights(ctx, source, from, until)
}

func (service *RepositoryService) EnsureCommitGraph(ctx context.Context, path string) (bool, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return false, err
	}
	return repo.EnsureCommitGraph(ctx)
}

func (service *RepositoryService) Compare(ctx context.Context, path, base, target string, mergeBase bool) (gitrepo.Comparison, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.Comparison{}, err
	}
	return repo.Compare(ctx, base, target, mergeBase)
}

func (service *RepositoryService) CompareFileDiff(ctx context.Context, path, from, target, file string) (gitrepo.Diff, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return gitrepo.Diff{}, err
	}
	return repo.CompareFileDiff(ctx, from, target, file)
}

func (service *RepositoryService) CreateTag(ctx context.Context, path, name, hash string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.CreateTag(ctx, name, hash)
}

func (service *RepositoryService) CheckReferenceName(ctx context.Context, path, name string, tag bool) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.CheckReferenceName(ctx, name, tag)
}

func (service *RepositoryService) ResolveCreationTarget(ctx context.Context, path, reference string) (string, error) {
	repo, err := service.manager.Get(path)
	if err != nil {
		return "", err
	}
	return repo.ResolveCreationTarget(ctx, reference)
}

func (service *RepositoryService) CreateBranchAt(ctx context.Context, path, name, hash string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.CreateBranchAt(ctx, name, hash)
}

func (service *RepositoryService) SwitchCreatedBranch(ctx context.Context, path, name, hash string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.SwitchCreatedBranch(ctx, name, hash)
}

func (service *RepositoryService) DeleteTag(ctx context.Context, path, name string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.DeleteTag(ctx, name)
}

func (service *RepositoryService) RenameBranch(ctx context.Context, path, oldName, newName string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.RenameBranch(ctx, oldName, newName)
}

func (service *RepositoryService) DeleteBranch(ctx context.Context, path, name string, force bool) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return repo.DeleteBranch(ctx, name, force)
}

func (service *RepositoryService) RevealRepository(path string) error {
	repo, err := service.manager.Get(path)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(repo.Path)
}
