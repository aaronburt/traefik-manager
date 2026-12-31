package restart

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	self        = "restarter"
	waiting     = ".next"
	replacesKey = "REPLACES_CONTAINER="
)

var containerFile = regexp.MustCompile(`/containers/([0-9a-f]{64})/\S* /etc/(?:hostname|hosts|resolv\.conf) `)

func ownID() string {
	b, _ := os.ReadFile("/proc/self/mountinfo")
	if m := containerFile.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

func (c container) name() string { return strings.TrimPrefix(c.Name, "/") }

func (c container) replaces() string {
	env, _ := c.Config["Env"].([]any)
	for _, v := range env {
		if s, _ := v.(string); strings.HasPrefix(s, replacesKey) {
			return strings.TrimPrefix(s, replacesKey)
		}
	}
	return ""
}

func (h *helper) open() error {
	p := h.socket + waiting
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", p)
	if err != nil {
		return err
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := os.Chmod(p, 0o666); err != nil {
		l.Close()
		return err
	}
	go func() { h.failed <- h.server.Serve(l) }()
	return nil
}

func (h *helper) take() error { return os.Rename(h.socket+waiting, h.socket) }

func (h *helper) serve() error {
	if err := h.open(); err != nil {
		return err
	}
	return h.take()
}

func (h *helper) begin(ctx context.Context) error {
	if h.me == "" {
		slog.Warn("could not tell which container this is, so the restarter can't update itself")
		return h.serve()
	}
	me, err := h.inspect(ctx, h.me)
	if err != nil {
		slog.Warn("could not look at this container, so the restarter can't update itself", "error", err)
		return h.serve()
	}
	h.name = strings.TrimSuffix(me.name(), kept)
	h.items = append(h.items, Item{ID: self, Container: h.name})
	if me.name() != h.name {
		return h.resume(ctx)
	}
	if id := me.replaces(); id != "" {
		if old, err := h.inspect(ctx, id); err == nil && old.name() == h.name+kept {
			return h.succeed(ctx, me, id)
		}
	}
	return h.serve()
}

func (h *helper) succeed(ctx context.Context, me container, old string) error {
	slog.Info("waiting for the old restarter to stop")
	h.claim("updating", self)
	defer h.release()
	if r, err := Updates(ctx, h.socket); err == nil {
		h.adopt(ctx, me, r.Items)
	}
	if err := h.open(); err != nil {
		return err
	}
	for {
		c, err := h.inspect(context.Background(), old)
		if errors.Is(err, errMissing) {
			break
		}
		if err == nil && !c.State.Running {
			err = h.call(context.Background(), http.MethodDelete, "/containers/"+old, nil, nil)
			if err == nil {
				break
			}
			if c, again := h.inspect(context.Background(), old); again == nil && !c.State.Running {
				slog.Warn("could not remove the old container", "container", h.name+kept, "error", err)
				break
			}
		}
		time.Sleep(h.every / 4)
	}
	slog.Info("took over from the old restarter")
	return h.take()
}

func (h *helper) adopt(ctx context.Context, me container, items []Item) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, mine := range h.items {
		for _, it := range items {
			if it.ID == mine.ID && it.Container == mine.Container {
				h.items[i] = it
			}
		}
		if mine.ID == self {
			it := Item{ID: self, Container: h.name, State: "updated"}
			it.Image, _ = me.Config["Image"].(string)
			if i, err := h.image(ctx, me.Image); err == nil {
				it.Version = i.version()
			}
			h.items[i] = it
		}
	}
}

func (h *helper) resume(ctx context.Context) error {
	next, err := h.inspect(ctx, h.name)
	if err == nil && next.replaces() != h.me {
		slog.Warn("another container has taken this one's name, so this one stops", "container", h.name)
		return h.stopSelf(ctx)
	}
	if err != nil && !errors.Is(err, errMissing) {
		return err
	}
	if err == nil {
		if err = h.answers(ctx, next.ID); err == nil {
			return h.stopSelf(ctx)
		}
	}
	slog.Warn("the restarter's update was interrupted, so the old one carries on", "error", err)
	return h.stay(ctx, next.ID)
}

func (h *helper) alone(ctx context.Context, me container) error {
	folder := ""
	for _, m := range me.Mounts {
		if m.Destination == filepath.Dir(h.socket) {
			folder = cmp.Or(m.Name, m.Source)
		}
	}
	if folder == "" {
		return fmt.Errorf("mount a volume at %s first, as in the README", filepath.Dir(h.socket))
	}
	var all []struct {
		ID     string `json:"Id"`
		Names  []string
		Mounts []struct {
			Name, Source string
			RW           bool
		}
	}
	if err := h.call(ctx, http.MethodGet, "/containers/json", nil, &all); err != nil {
		return err
	}
	for _, c := range all {
		if c.ID == me.ID || slices.ContainsFunc(h.items, func(it Item) bool { return it.ID == "manager" && slices.Contains(c.Names, "/"+it.Container) }) {
			continue
		}
		for _, m := range c.Mounts {
			if m.RW && cmp.Or(m.Name, m.Source) == folder {
				return fmt.Errorf("%s can also write to the restarter's folder, so it may be a second restarter. Stop it first", path.Base(strings.Join(c.Names, "")))
			}
		}
	}
	return nil
}

func (h *helper) handOver(ctx context.Context) error {
	me, err := h.inspect(ctx, h.me)
	if err != nil {
		return err
	}
	if err := h.alone(ctx, me); err != nil {
		return err
	}
	ref, _ := me.Config["Image"].(string)
	old, err := h.running(ctx, me.Image)
	if err != nil {
		return err
	}
	next, err := h.image(ctx, ref)
	if err != nil {
		return err
	}
	if next.ID == me.Image {
		return nil
	}
	config, endpoints := recreated(me, old, next.ID)
	env, _ := config["Env"].([]any)
	config["Env"] = append(slices.DeleteFunc(env, func(v any) bool {
		s, _ := v.(string)
		return strings.HasPrefix(s, replacesKey)
	}), replacesKey+me.ID)

	if stale, err := h.inspect(ctx, h.name+kept); err == nil && stale.ID != me.ID {
		if err := h.call(ctx, http.MethodDelete, "/containers/"+stale.ID, nil, nil); err != nil {
			return err
		}
	}
	if err := os.Remove(h.socket + waiting); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := h.call(ctx, http.MethodPost, "/containers/"+me.ID+"/rename?name="+url.QueryEscape(h.name+kept), nil, nil); err != nil {
		return err
	}
	made, err := h.createLike(ctx, me, h.name, config, endpoints)
	if err == nil {
		err = h.call(ctx, http.MethodPost, "/containers/"+made+"/start", nil, nil)
	}
	if err == nil {
		err = h.answers(ctx, made)
	}
	if err == nil {
		slog.Info("the new restarter answers, so this one stops")
		err = h.stopSelf(ctx)
	}
	if err == nil {
		return nil
	}
	if back := h.stay(ctx, made); back != nil {
		slog.Error("could not undo the restarter's update", "error", back)
		return fmt.Errorf("%w, and it could not be undone: %w", err, back)
	}
	return fmt.Errorf("%w, so the old one carries on", err)
}

func (h *helper) answers(ctx context.Context, id string) error {
	start := time.Now()
	for {
		c, err := h.inspect(ctx, id)
		if err != nil {
			return err
		}
		if !c.State.Running || c.State.Restarting || c.RestartCount > 0 {
			return errors.New("the new container stopped")
		}
		if _, err := Updates(ctx, h.socket+waiting); err == nil {
			return nil
		}
		if time.Since(start) >= h.patience {
			return errors.New("the new container did not answer")
		}
		time.Sleep(h.every)
	}
}

func (h *helper) stopSelf(ctx context.Context) error {
	return h.call(ctx, http.MethodPost, "/containers/"+h.me+"/stop?t=10", nil, nil)
}

func (h *helper) stay(ctx context.Context, made string) error {
	if made != "" {
		if err := h.call(ctx, http.MethodDelete, "/containers/"+made+"?force=true", nil, nil); err != nil && !errors.Is(err, errMissing) {
			return err
		}
	}
	return errors.Join(
		h.call(ctx, http.MethodPost, "/containers/"+h.me+"/rename?name="+url.QueryEscape(h.name), nil, nil),
		h.serve(),
	)
}
