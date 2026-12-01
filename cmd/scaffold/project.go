package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

func stageProject(root, stage string) error {
	skipped := []string{".env", "config.yaml", "server", "dist", "web/node_modules", "internal/httpapi/frontend/dist/app"}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		target := filepath.Join(stage, relative)
		if entry.Name() == ".git" || slices.Contains(skipped, filepath.ToSlash(relative)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func publishProject(stage, root string, deletions []string) error {
	if err := filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(stage, path)
		if err != nil {
			return err
		}
		target := filepath.Join(root, relative)
		next, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		current, err := os.ReadFile(target)
		if err == nil && bytes.Equal(current, next) {
			return nil
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, next, info.Mode().Perm())
	}); err != nil {
		return err
	}
	for _, path := range deletions {
		if err := os.RemoveAll(filepath.Join(root, path)); err != nil {
			return fmt.Errorf("delete %s: %w", path, err)
		}
	}
	return nil
}
