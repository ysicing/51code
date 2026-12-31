// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ysicing/51code/internal/gitrepo"
)

func TestCloneOpensAndPersistsRepository(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	source := t.TempDir()
	if output, err := exec.Command("git", "init", "-b", "main", source).CombinedOutput(); err != nil {
		t.Fatalf("init: %v: %s", err, output)
	}
	settings := filepath.Join(t.TempDir(), "settings", "recent.json")
	manager, err := New(settings)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := gitrepo.Clone(t.Context(), source, t.TempDir(), "clone")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Add(t.Context(), []string{repo.Path}, ""); err != nil {
		t.Fatal(err)
	}
	state, err := manager.Open(t.Context(), repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	if state.Name != "clone" || !state.Unborn || state.Branch != "main" {
		t.Fatalf("unexpected snapshot: %+v", state)
	}
	if _, err := manager.Get(state.Path); err != nil {
		t.Fatalf("clone was not opened: %v", err)
	}
	reopened, err := New(settings)
	if err != nil {
		t.Fatal(err)
	}
	recent := reopened.Library().Repositories
	if len(recent) != 1 || recent[0].Path != state.Path {
		t.Fatalf("clone was not persisted: %+v", recent)
	}
}
