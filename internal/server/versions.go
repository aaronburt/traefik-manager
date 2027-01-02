package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	linediff "github.com/go-git/go-git/v5/utils/diff"
	"github.com/sergi/go-diff/diffmatchpatch"

	"github.com/aaronburt/traefik-manager/internal/config"
	"github.com/aaronburt/traefik-manager/internal/store"
	"github.com/aaronburt/traefik-manager/internal/versions"
)

const (
	aroundOne = 3
	mostLines = 400
	longLine  = 400
	mostItems = 30
	diffTime  = 2 * time.Second
)

type line [2]string

func lineDiff(before, after string, around int) []line {
	all := []line{}
	if before == after {
		return all
	}
	sign := map[diffmatchpatch.Operation]string{diffmatchpatch.DiffDelete: "-", diffmatchpatch.DiffInsert: "+", diffmatchpatch.DiffEqual: " "}
	parts := linediff.DoWithTimeout(before, after, diffTime)
	for n, d := range parts {
		ls := strings.Split(strings.TrimSuffix(d.Text, "\n"), "\n")
		if d.Type != diffmatchpatch.DiffEqual {
			for _, l := range ls {
				all = append(all, line{sign[d.Type], shortLine(l)})
			}
			continue
		}
		head, tail := around, around
		if n == 0 {
			head = 0
		}
		if n == len(parts)-1 {
			tail = 0
		}
		for i, l := range ls {
			switch rest := len(ls) - tail; {
			case i < head || i >= rest || rest-head < 2:
				all = append(all, line{" ", shortLine(l)})
			case i == head:
				all = append(all, line{" ", fmt.Sprintf("… %d unchanged lines", rest-head)})
			}
		}
	}
	if n := len(all); n > mostLines {
		all = append(all[:mostLines:mostLines], line{" ", fmt.Sprintf("… %d more lines", n-mostLines)})
	}
	return all
}

func shortLine(s string) string {
	if r := []rune(s); len(r) > longLine {
		return string(r[:longLine]) + "…"
	}
	return s
}

func inPlace(kind, name string, v map[string]any) string {
	if v == nil {
		return ""
	}
	top, sub, _ := strings.Cut(kind, "/")
	if kind == config.Certificates {
		return config.YAML(map[string]any{top: map[string]any{sub: []any{v}}})
	}
	return config.YAML(map[string]any{top: map[string]any{sub: map[string]any{name: v}}})
}

type difference struct {
	change
	Label string `json:"label,omitempty"`
	Lines []line `json:"lines"`
	Undo  bool   `json:"undo,omitempty"`
}

func (s *Server) difference(p store.Person, d config.Diff) difference {
	out := difference{change: s.shape(p, d.Change), Label: s.Config.Label(d.Change)}
	if d.Kind == config.WholeFile || d.Kind == config.MainFile {
		out.Lines = lineDiff(d.Old, d.New, aroundOne)
	} else {
		a, b := briefChange(d.Before, d.After)
		out.Lines = lineDiff(inPlace(d.Kind, d.Name, a), inPlace(d.Kind, d.Name, b), mostLines)
	}
	out.BeforeYAML, out.AfterYAML = "", ""
	return out
}

func trim(v versions.Version) versions.Version {
	if len(v.Items) > mostItems {
		v.Items = append(v.Items[:mostItems:mostItems], versions.Item{Kind: "more", Name: fmt.Sprint(len(v.Items) - mostItems)})
	}
	v.Left = nil
	return v
}

func (s *Server) listVersions(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	list, live, why, err := s.Config.VersionList()
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		list[i] = trim(list[i])
	}
	reply(w, 200, map[string]any{"on": !s.Store.Get().Versions.Off, "versions": list, "live": live, "error": why})
}

func (s *Server) getVersion(w http.ResponseWriter, r *http.Request, p store.Person) {
	v, ds, err := s.Config.Version(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	_, draft, _, err := s.Config.Sets()
	if err != nil {
		fail(w, err)
		return
	}
	_, live, _, err := s.Config.VersionList()
	if err != nil {
		fail(w, err)
		return
	}
	out := []difference{}
	for _, d := range ds {
		x := s.difference(p, d)
		x.Undo = s.Config.Differs(d, draft)
		out = append(out, x)
	}
	reply(w, 200, map[string]any{"version": trim(v), "live": v.ID == live, "changes": out})
}

func (s *Server) planRestore(w http.ResponseWriter, r *http.Request, p store.Person) {
	plan, err := s.Config.PlanRestore(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	out := []difference{}
	for _, d := range plan.Diffs {
		out = append(out, s.difference(p, d))
	}
	kept := plan.Kept
	if kept == nil {
		kept = []string{}
	}
	reply(w, 200, map[string]any{"version": trim(plan.Version), "changes": out, "main": plan.Main, "kept": kept})
}

func (s *Server) restoreVersion(w http.ResponseWriter, r *http.Request, p store.Person) {
	ctx, cancel := detached(r, time.Minute)
	defer cancel()
	res, err := s.Config.Restore(ctx, p.Name, r.PathValue("id"), s.PublicURL)
	if err != nil {
		fail(w, err)
		return
	}
	slog.Info("version restored", "version", r.PathValue("id"), "by", p.Name)
	reply(w, 200, res)
}

func (s *Server) putBack(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		Kind, Name string
		Before     bool
	}
	if !read(w, r, &in) {
		return
	}
	if err := s.Config.PutBack(r.Context(), p.Name, r.PathValue("id"), in.Kind, in.Name, in.Before); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) itemVersions(w http.ResponseWriter, r *http.Request, p store.Person) {
	list, err := s.Config.ItemVersions(kindOf(r), r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	type itemVersion struct {
		versions.Version
		Live   bool        `json:"live"`
		Change *difference `json:"change,omitempty"`
		Kept   bool        `json:"kept"`
	}
	out := []itemVersion{}
	for _, v := range list {
		x := itemVersion{Version: v.Version, Live: v.Live, Kept: v.After != nil}
		x.Items = nil
		if v.How != versions.First {
			d := s.difference(p, v.Diff)
			x.Change = &d
		}
		out = append(out, x)
	}
	reply(w, 200, map[string]any{"on": !s.Store.Get().Versions.Off, "versions": out})
}

func (s *Server) getVersions(w http.ResponseWriter, _ *http.Request, _ store.Person) {
	out, err := s.Config.VersionSettings()
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, out)
}

func (s *Server) setVersions(w http.ResponseWriter, r *http.Request, p store.Person) {
	var in struct {
		On   bool
		Left []string
	}
	if !read(w, r, &in) {
		return
	}
	if err := s.Config.KeepVersions(p.Name, in.On, in.Left); err != nil {
		fail(w, err)
		return
	}
	slog.Info("version settings changed", "on", in.On, "by", p.Name)
	s.getVersions(w, r, p)
}

func (s *Server) clearVersions(w http.ResponseWriter, _ *http.Request, p store.Person) {
	if err := s.Config.ClearVersions(); err != nil {
		fail(w, err)
		return
	}
	slog.Info("all versions deleted", "by", p.Name)
	w.WriteHeader(http.StatusNoContent)
}
