package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/traefik"
)

const sandbox = "sandbox allow-scripts"

func (s *Server) ownService(r *http.Request) (string, error) {
	v, err := s.look(r)
	if err != nil {
		return "", err
	}
	if hits := traefik.Match(s.PublicURL, v.files.Candidates(v.live)); len(hits) > 0 {
		if e, ok := v.files.Get("http/routers", hits[0].Name); ok {
			if n := fmt.Sprint(pick(e.Value, "service")); n != "" {
				return n, nil
			}
		}
		if v.live != nil {
			for _, it := range v.live.Items["http/routers"] {
				n, _ := pick(it.Raw, "service").(string)
				if it.Name != hits[0].Name || n == "" {
					continue
				}
				if !strings.Contains(n, "@") {
					n += "@" + it.Provider
				}
				return n, nil
			}
		}
	}
	return "", &config.Error{Message: fmt.Sprintf("The manager serves error pages through its own route, and no route in Traefik leads to %s. Add one first.", s.PublicURL)}
}

func (s *Server) addErrorPage(w http.ResponseWriter, r *http.Request, _ store.Person) {
	var in struct {
		Name    string `json:"name"`
		HTML    string `json:"html"`
		Service string `json:"service"`
	}
	if !readUpTo(w, r, &in, 8<<20) {
		return
	}
	if in.Service == "" {
		var err error
		if in.Service, err = s.ownService(r); err != nil {
			fail(w, err)
			return
		}
	}
	page, err := s.Config.AddPage(in.Name, []byte(in.HTML))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusCreated, map[string]string{"service": in.Service, "query": "/error-pages/" + page + "/{status}"})
}

func (s *Server) getErrorPage(w http.ResponseWriter, r *http.Request, _ store.Person) {
	b, err := s.Config.Page(r.PathValue("page"))
	if errors.Is(err, fs.ErrNotExist) {
		problem(w, http.StatusNotFound, "The page's file is missing from the error-pages folder.")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]string{"html": string(b)})
}

func sendPage(w http.ResponseWriter, html, status string) {
	code, err := strconv.Atoi(status)
	if err != nil || code < 100 || code > 599 {
		problem(w, http.StatusNotFound, "There is no such page.")
		return
	}
	message := http.StatusText(code)
	if message == "" {
		message = "Error"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = strings.NewReplacer("{{status}}", strconv.Itoa(code), "{{message}}", message).WriteString(w, html)
}

func (s *Server) errorPage(w http.ResponseWriter, r *http.Request) {
	b, err := s.Config.Page(r.PathValue("page"))
	if err != nil {
		problem(w, http.StatusNotFound, "There is no such page.")
		return
	}
	w.Header().Del("Content-Security-Policy")
	if strings.EqualFold(r.Host, s.PublicURL.Host) || strings.EqualFold(r.Header.Get("X-Forwarded-Host"), s.PublicURL.Host) {
		w.Header().Set("Content-Security-Policy", sandbox)
	}
	sendPage(w, string(b), r.PathValue("status"))
}

func (s *Server) previewErrorPage(w http.ResponseWriter, r *http.Request, _ store.Person) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := r.ParseForm(); err != nil {
		problem(w, http.StatusBadRequest, "The request is not valid: %s", err)
		return
	}
	w.Header().Set("Content-Security-Policy", sandbox+"; frame-ancestors 'self'")
	sendPage(w, r.PostForm.Get("html"), r.PostForm.Get("status"))
}
