package restart

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (h *helper) logRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /access-log", func(w http.ResponseWriter, _ *http.Request) {
		if err := writable(filepath.Dir(h.log)); err != nil {
			http.Error(w, "The restart helper can't write to Traefik's log folder", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /access-log/empty", func(w http.ResponseWriter, _ *http.Request) {
		if err := empty(h.log); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".restarter-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

func empty(path string) error {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("the access log is not an ordinary file")
	}
	return os.Truncate(path, 0)
}

func tell(ctx context.Context, socket, method, path string) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://restarter"+path, nil)
	if err != nil {
		return err
	}
	res, err := dial(socket, 5*time.Second).Do(req)
	if err != nil {
		return errors.New("the restart helper is not running")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return fmt.Errorf("%s", strings.TrimSpace(string(b)))
	}
	return nil
}

func CanEmptyLog(ctx context.Context, socket string) error {
	return tell(ctx, socket, http.MethodGet, "/access-log")
}

func EmptyLog(ctx context.Context, socket string) error {
	return tell(ctx, socket, http.MethodPost, "/access-log/empty")
}
