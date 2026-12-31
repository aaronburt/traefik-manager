package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	pagesDir = "error-pages"
	keepPage = 24 * time.Hour
	maxPage  = 1 << 20
)

var ours = regexp.MustCompile(`-[0-9a-f]{8}\.html$`)

func (m *Manager) Page(page string) ([]byte, error) {
	if !nameOK.MatchString(page) {
		return nil, fs.ErrNotExist
	}
	return os.ReadFile(filepath.Join(m.Dir, pagesDir, page+".html"))
}

func (m *Manager) AddPage(name string, html []byte) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case !nameOK.MatchString(name):
		return "", refuse("Use letters, numbers, hyphens, dots and underscores for the name.")
	case len(bytes.TrimSpace(html)) == 0:
		return "", refuse("Write the page first.")
	case len(html) > maxPage:
		return "", refuse("The page is larger than 1 MB.")
	}
	dir := filepath.Join(m.Dir, pagesDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := m.dropPages(dir); err != nil {
		return "", err
	}
	sum := sha256.Sum256(html)
	page := name + "-" + hex.EncodeToString(sum[:4])
	return page, store.WriteFile(filepath.Join(dir, page+".html"), html, 0o644)
}

func (m *Manager) dropPages(dir string) error {
	list, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var old []string
	for _, f := range list {
		if st, err := f.Info(); err == nil && st.Mode().IsRegular() && ours.MatchString(f.Name()) && time.Since(st.ModTime()) > keepPage {
			old = append(old, f.Name())
		}
	}
	if len(old) == 0 {
		return nil
	}
	files, err := m.load(true)
	if err != nil {
		return err
	}
	data := m.Store.Get()
	kept, err := json.Marshal([]any{data.Drafts, data.Applied})
	if err != nil {
		return err
	}
	for _, n := range old {
		page := []byte(strings.TrimSuffix(n, ".html"))
		used := bytes.Contains(kept, page)
		for _, f := range files {
			used = used || bytes.Contains(f.Content, page)
		}
		if !used {
			if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
