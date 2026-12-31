// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ysicing/51code/internal/workspace"

	"github.com/egoist/mygo"
)

func TestRenamedApplicationKeepsLegacyData(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		legacy string
	}{
		{name: "51Code", legacy: "XSourceTree"},
		{name: "51Code Dev", legacy: "XSourceTree Dev"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("XDG_CONFIG_HOME", home)
			t.Setenv("APPDATA", home)
			config, err := os.UserConfigDir()
			if err != nil {
				t.Fatal(err)
			}
			directory := filepath.Join(config, scenario.legacy)
			if err := os.MkdirAll(directory, 0700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{
				"recent.json":       `[{"Name":"kept","Path":"/legacy/repository"}]`,
				"native-state.json": `{"appearance":"深色","drafts":{"/legacy/repository":"未提交草稿"}}`,
				"locale":            "zh-Hant",
			}
			for name, content := range files {
				writeNativeFile(t, directory, name, content)
			}
			application := mygo.App
			previousName := application.Name()
			t.Cleanup(func() {
				application.SetName(previousName)
				application.SetPath(mygo.PathUserData, "")
			})
			application.SetName(scenario.name)
			if err := preserveLegacyApplicationIdentity(application); err != nil {
				t.Fatal(err)
			}
			if application.Name() != scenario.legacy {
				t.Fatalf("单实例锁身份未沿用旧名称: %s", application.Name())
			}
			application.SetName(scenario.name)
			actual, err := application.Path(mygo.PathUserData)
			if err != nil || actual != directory {
				t.Fatalf("数据目录不兼容: %q, %v", actual, err)
			}
			manager, err := workspace.New(filepath.Join(actual, "recent.json"))
			if err != nil {
				t.Fatal(err)
			}
			if recent := manager.Library().Repositories; len(recent) != 1 || recent[0].Path != "/legacy/repository" {
				t.Fatalf("旧仓库列表丢失: %+v", recent)
			}
			app := newNativeApp(&RepositoryService{manager: manager}, filepath.Join(actual, "native-state.json"))
			defer app.cancel()
			if app.prefs.Appearance != appearanceDark || app.prefs.Drafts["/legacy/repository"] != "未提交草稿" {
				t.Fatalf("旧设置或草稿丢失: %+v", app.prefs)
			}
			for name, content := range files {
				data, err := os.ReadFile(filepath.Join(directory, name))
				if err != nil || string(data) != content {
					t.Fatalf("改名覆盖了旧文件 %s: %v", name, err)
				}
			}
		})
	}
}

func TestRenamedApplicationKeepsIsolatedDataOverride(t *testing.T) {
	application := mygo.App
	previousName := application.Name()
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathUserData, "")
	})
	application.SetName("51Code Dev")
	directory := t.TempDir()
	application.SetPath(mygo.PathUserData, directory)
	if err := preserveLegacyApplicationIdentity(application); err != nil {
		t.Fatal(err)
	}
	application.SetName("51Code Dev")
	actual, err := application.Path(mygo.PathUserData)
	if err != nil || actual != directory {
		t.Fatalf("自动化数据隔离被覆盖: %q, %v", actual, err)
	}
}

func TestRenamedApplicationRejectsUnavailableLegacyDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	writeNativeFile(t, config, "XSourceTree", "not a directory")
	application := mygo.App
	previousName := application.Name()
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathUserData, "")
	})
	application.SetName("51Code")
	if err := preserveLegacyApplicationIdentity(application); err == nil {
		t.Fatal("旧目录不可用时不应静默切换到空配置")
	}
}

func TestWindowsPortableDataDirectory(t *testing.T) {
	application := mygo.App
	previousName := application.Name()
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathExe, "")
		application.SetPath(mygo.PathUserData, "")
		application.SetPath(mygo.PathCache, "")
	})
	program := t.TempDir()
	application.SetPath(mygo.PathExe, filepath.Join(program, "51Code.exe"))
	legacy := t.TempDir()
	application.SetPath(mygo.PathUserData, legacy)
	for _, scenario := range []struct {
		name     string
		platform string
		marker   bool
	}{
		{name: "Windows without marker", platform: "windows"},
		{name: "other platform with marker", platform: "darwin", marker: true},
		{name: "Windows with marker", platform: "windows", marker: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			application.SetName("51Code")
			if scenario.marker {
				writeNativeFile(t, program, ".portable", "")
			}
			if err := configureApplicationIdentity(application, scenario.platform, ""); err != nil {
				t.Fatal(err)
			}
			want := legacy
			if scenario.platform == "windows" && scenario.marker {
				want = filepath.Join(program, "data")
			}
			got, err := application.Path(mygo.PathUserData)
			if err != nil || got != want {
				t.Fatalf("数据目录 = %q, %v，预期 %q", got, err, want)
			}
			if _, err := os.Stat(got); err != nil {
				t.Fatal(err)
			}
			if scenario.platform == "windows" && scenario.marker {
				cache, err := application.Path(mygo.PathCache)
				if err != nil || cache != filepath.Join(want, "cache") {
					t.Fatalf("便携缓存目录 = %q, %v", cache, err)
				}
			}
			if portable := scenario.platform == "windows" && scenario.marker; (application.Name() != "XSourceTree") != portable {
				t.Fatalf("单实例锁身份变更: %s", application.Name())
			}
		})
	}
}

func TestWindowsPortableCopiesHaveSeparateLocks(t *testing.T) {
	application := mygo.App
	previousName := application.Name()
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathExe, "")
		application.SetPath(mygo.PathUserData, "")
		application.SetPath(mygo.PathCache, "")
	})
	first, second := t.TempDir(), t.TempDir()
	for _, program := range []string{first, second} {
		writeNativeFile(t, program, ".portable", "")
	}
	lock := func(program string) string {
		t.Helper()
		application.SetName("51Code")
		application.SetPath(mygo.PathExe, filepath.Join(program, "51Code.exe"))
		if err := configureApplicationIdentity(application, "windows", ""); err != nil {
			t.Fatal(err)
		}
		return application.Name()
	}
	firstLock := lock(first)
	if firstLock == "XSourceTree" || lock(second) == firstLock || lock(first) != firstLock {
		t.Fatal("安装版、不同便携目录、同一便携目录没有按数据目录区分锁")
	}
	if runtime.GOOS != "windows" {
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(first, alias); err != nil {
			t.Fatal(err)
		}
		if lock(alias) != firstLock {
			t.Fatal("同一便携目录的符号链接获得了不同的锁")
		}
	}
}

func TestWindowsPortableRespectsAutomationDataDirectory(t *testing.T) {
	application := mygo.App
	previousName := application.Name()
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathExe, "")
		application.SetPath(mygo.PathUserData, "")
		application.SetPath(mygo.PathCache, "")
	})
	program, automation := t.TempDir(), t.TempDir()
	writeNativeFile(t, program, ".portable", "")
	application.SetName("51Code")
	application.SetPath(mygo.PathExe, filepath.Join(program, "51Code.exe"))
	if err := configureApplicationIdentity(application, "windows", automation); err != nil {
		t.Fatal(err)
	}
	if data, err := application.Path(mygo.PathUserData); err != nil || data != automation {
		t.Errorf("自动化数据目录被覆盖: %q, %v", data, err)
	}
	if cache, err := application.Path(mygo.PathCache); err != nil || cache != filepath.Join(automation, "cache") {
		t.Errorf("自动化缓存目录未隔离: %q, %v", cache, err)
	}
	if _, err := os.Stat(filepath.Join(program, "data")); !os.IsNotExist(err) {
		t.Errorf("自动化触碰了便携数据目录: %v", err)
	}
	if application.Name() != "XSourceTree" {
		t.Errorf("自动化应用误用了便携锁: %q", application.Name())
	}
}

func TestAutomationPrunesOnlyItsOwnRepositoryCache(t *testing.T) {
	userDirectory := t.TempDir()
	t.Setenv("HOME", userDirectory)
	t.Setenv("XDG_CACHE_HOME", userDirectory)
	t.Setenv("LOCALAPPDATA", userDirectory)
	userCache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	normalLanguages := filepath.Join(userCache, "51code", "repository-languages")
	automation := t.TempDir()
	automationLanguages := filepath.Join(automation, "cache", "repository-languages")
	const staleRepository = "/stale/project"
	for _, directory := range []string{normalLanguages, automationLanguages} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(repositoryLanguageCachePath(directory, staleRepository), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	application := mygo.App
	previousName, previousAutomation := application.Name(), automationDataDirectory
	t.Cleanup(func() {
		automationDataDirectory = previousAutomation
		application.SetName(previousName)
		application.SetPath(mygo.PathUserData, "")
		application.SetPath(mygo.PathCache, "")
	})
	automationDataDirectory = automation
	if err := configureApplicationIdentity(application, runtime.GOOS, automationDataDirectory); err != nil {
		t.Fatal(err)
	}
	root, err := repositoryCacheRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != filepath.Join(automation, "cache") && root != filepath.Join(userCache, "51code") {
		t.Fatalf("缓存根目录超出测试范围: %q", root)
	}
	pruneRepositoryLanguageCache(t.Context(), filepath.Join(root, "repository-languages"), []string{"/test/project"})
	if _, err := os.Stat(repositoryLanguageCachePath(normalLanguages, staleRepository)); err != nil {
		t.Errorf("自动化清理影响了普通实例的缓存: %v", err)
	}
	if _, err := os.Stat(repositoryLanguageCachePath(automationLanguages, staleRepository)); !os.IsNotExist(err) {
		t.Errorf("自动化实例的过期缓存未清理: %v", err)
	}
}

func TestWindowsPortableDataDirectoryReportsFailureWithoutFallback(t *testing.T) {
	application := mygo.App
	program, previous := t.TempDir(), t.TempDir()
	application.SetPath(mygo.PathExe, filepath.Join(program, "51Code.exe"))
	application.SetPath(mygo.PathUserData, previous)
	t.Cleanup(func() {
		application.SetPath(mygo.PathExe, "")
		application.SetPath(mygo.PathUserData, "")
	})
	writeNativeFile(t, program, ".portable", "")
	writeNativeFile(t, program, "data", "")
	if err := configureApplicationIdentity(application, "windows", ""); err == nil {
		t.Fatal("便携数据目录不可用时应报错")
	}
	if path, err := application.Path(mygo.PathUserData); err != nil || path != previous {
		t.Fatalf("便携目录失败后改写了数据目录: %q, %v", path, err)
	}
}

func TestWindowsPortableMarkerDirectoryReportsFailureWithoutFallback(t *testing.T) {
	application := mygo.App
	previousName := application.Name()
	program, previousData, previousCache := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(program, ".portable"), 0700); err != nil {
		t.Fatal(err)
	}
	application.SetPath(mygo.PathExe, filepath.Join(program, "51Code.exe"))
	application.SetPath(mygo.PathUserData, previousData)
	application.SetPath(mygo.PathCache, previousCache)
	t.Cleanup(func() {
		application.SetName(previousName)
		application.SetPath(mygo.PathExe, "")
		application.SetPath(mygo.PathUserData, "")
		application.SetPath(mygo.PathCache, "")
	})
	if err := configureApplicationIdentity(application, "windows", ""); err == nil {
		t.Error("便携模式标记是目录时应报错")
	}
	if path, err := application.Path(mygo.PathUserData); err != nil || path != previousData {
		t.Errorf("便携模式标记无效后改写了数据目录: %q, %v", path, err)
	}
	if path, err := application.Path(mygo.PathCache); err != nil || path != previousCache {
		t.Errorf("便携模式标记无效后改写了缓存目录: %q, %v", path, err)
	}
}
