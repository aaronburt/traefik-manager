package restart

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestEmptiesOnlyAnOrdinaryFile(t *testing.T) {
	dir := t.TempDir()
	other, log := filepath.Join(dir, "other"), filepath.Join(dir, "access.log")
	if err := os.WriteFile(other, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&helper{log: log}).logRoutes(mux)
	do := func(method, path string) int {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w.Code
	}
	if do("GET", "/access-log") != 204 || do("POST", "/access-log/empty") != 204 {
		t.Fatal("a log that is not there yet is fine")
	}
	if err := os.Symlink(other, log); err != nil {
		t.Skip(err)
	}
	if do("POST", "/access-log/empty") != 409 {
		t.Fatal("followed a link")
	}
	os.Remove(log)
	if err := os.WriteFile(log, []byte("line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if do("POST", "/access-log/empty") != 204 {
		t.Fatal("not emptied")
	}
	if b, _ := os.ReadFile(log); len(b) != 0 {
		t.Fatal(string(b))
	}
}
