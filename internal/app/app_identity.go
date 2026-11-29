// Copyright 2026 ysicing
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

var automationDataDirectory string

func configureApplicationIdentity(app *mygo.Application, platform, automationDir string) error {
	if automationDir != "" {
		app.SetPath(mygo.PathUserData, automationDir)
		app.SetPath(mygo.PathCache, filepath.Join(automationDir, "cache"))
		return preserveLegacyApplicationIdentity(app)
	}
	if platform == "windows" {
		executable, err := app.Path(mygo.PathExe)
		if err != nil {
			return err
		}
		program := filepath.Dir(executable)
		marker, err := os.Stat(filepath.Join(program, ".portable"))
		switch {
		case err == nil:
			if !marker.Mode().IsRegular() {
				return errors.New("portable mode marker is not a regular file")
			}
			directory := filepath.Join(program, "data")
			if err := os.MkdirAll(directory, 0700); err != nil {
				return fmt.Errorf("create portable data directory: %w", err)
			}
			canonical, err := filepath.EvalSymlinks(directory)
			if err != nil {
				return fmt.Errorf("resolve portable data directory: %w", err)
			}
			app.SetName(fmt.Sprintf("XSourceTree Portable-%x", sha256.Sum256([]byte(canonical))))
			app.SetPath(mygo.PathUserData, directory)
			app.SetPath(mygo.PathCache, filepath.Join(directory, "cache"))
			return nil
		case err != nil && !errors.Is(err, os.ErrNotExist):
			return fmt.Errorf("read portable mode marker: %w", err)
		default:
			if directory, err := os.UserCacheDir(); err == nil {
				app.SetPath(mygo.PathCache, filepath.Join(directory, "51code"))
			}
		}
	}
	return preserveLegacyApplicationIdentity(app)
}

func repositoryCacheRoot() (string, error) {
	if automationDataDirectory != "" || runtime.GOOS == "windows" {
		return mygo.App.Path(mygo.PathCache)
	}
	directory, err := os.UserCacheDir()
	return filepath.Join(directory, "51code"), err
}

func preserveLegacyApplicationIdentity(app *mygo.Application) error {
	legacyName := "XSourceTree"
	if app.Name() == "51Code Dev" {
		legacyName += " Dev"
	}
	app.SetName(legacyName)
	directory, err := app.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	app.SetPath(mygo.PathUserData, directory)
	return nil
}
