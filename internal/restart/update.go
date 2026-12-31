package restart

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"
)

const (
	kept         = "-before-update"
	composeImage = "com.docker.compose.image"
	versionLabel = "org.opencontainers.image.version"
	busy         = "Busy with something else. Try again in a moment"
)

type Item struct {
	ID        string `json:"id"`
	Container string `json:"container"`
	Image     string `json:"image,omitempty"`
	Version   string `json:"version,omitempty"`
	Latest    string `json:"latest,omitempty"`
	State     string `json:"state,omitempty"`
	Error     string `json:"error,omitempty"`
}

type Report struct {
	Enabled bool   `json:"enabled"`
	Busy    string `json:"busy,omitempty"`
	Which   string `json:"which,omitempty"`
	Items   []Item `json:"items"`
}

type container struct {
	ID           string `json:"Id"`
	Name         string
	Image        string
	RestartCount int
	State        struct {
		Running    bool
		Restarting bool
		Health     *struct{ Status string }
	}
	Config     map[string]any
	HostConfig map[string]any
	Mounts     []struct {
		Type, Name, Source, Destination string
		RW                              bool
	}
	NetworkSettings         struct{ Networks map[string]map[string]any }
	ImageManifestDescriptor struct{ Digest string }
}

type image struct {
	ID     string `json:"Id"`
	Config map[string]any
}

func (i image) version() string {
	labels, _ := i.Config["Labels"].(map[string]any)
	v, _ := labels[versionLabel].(string)
	return v
}

var errMissing = errors.New("there is no container with this name")

func (h *helper) send(ctx context.Context, method, path string, in any) (*http.Response, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, body)
	if err != nil {
		return nil, err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := h.docker.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Docker did not answer: %w", err)
	}
	if res.StatusCode < 300 || res.StatusCode == http.StatusNotModified {
		return res, nil
	}
	defer res.Body.Close()
	var why struct{ Message string }
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<12)).Decode(&why)
	if res.StatusCode == http.StatusNotFound && strings.HasPrefix(path, "/containers/") {
		return nil, errMissing
	}
	return nil, fmt.Errorf("Docker refused: %s", cmp.Or(why.Message, res.Status))
}

func (h *helper) call(ctx context.Context, method, path string, in, out any) error {
	res, err := h.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (h *helper) inspect(ctx context.Context, name string) (c container, err error) {
	err = h.call(ctx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/json", nil, &c)
	return c, err
}

func (h *helper) image(ctx context.Context, ref string) (i image, err error) {
	err = h.call(ctx, http.MethodGet, "/images/"+ref+"/json", nil, &i)
	return i, err
}

func (h *helper) running(ctx context.Context, id string) (image, error) {
	if i, ok := h.seen[id]; ok {
		return i, nil
	}
	i, err := h.image(ctx, id)
	if err != nil {
		return i, errors.New("Docker no longer has the image this container runs. Run docker compose up -d once, then check again")
	}
	h.seen[id] = i
	return i, nil
}

func splitTag(ref string) (repo, tag string) {
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		return ref[:i], ref[i+1:]
	}
	return ref, "latest"
}

func (h *helper) pull(ctx context.Context, ref string) error {
	repo, tag := splitTag(ref)
	res, err := h.send(ctx, http.MethodPost, "/images/create?"+url.Values{"fromImage": {repo}, "tag": {tag}}.Encode(), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	d := json.NewDecoder(res.Body)
	for {
		var m struct{ Error string }
		if err := d.Decode(&m); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("the download stopped: %w", err)
		}
		if m.Error != "" {
			return fmt.Errorf("Docker could not download the image: %s", m.Error)
		}
	}
}

func (h *helper) look(ctx context.Context, it Item) Item {
	it = Item{ID: it.ID, Container: it.Container}
	failed := func(err error) Item {
		it.State, it.Error = "failed", err.Error()
		return it
	}
	c, err := h.inspect(ctx, it.Container)
	if err != nil {
		return failed(err)
	}
	it.Image, _ = c.Config["Image"].(string)
	old, err := h.running(ctx, c.Image)
	if err != nil {
		return failed(err)
	}
	it.Version = old.version()
	if strings.Contains(it.Image, "@") || strings.HasPrefix(it.Image, "sha256:") {
		it.State = "pinned"
		return it
	}
	if err := h.pull(ctx, it.Image); err != nil {
		return failed(err)
	}
	next, err := h.image(ctx, it.Image)
	if err != nil {
		return failed(err)
	}
	it.State = "current"
	if next.ID != c.Image {
		it.State, it.Latest = "available", next.version()
	}
	return it
}

func recreated(c container, old image, next string) (config map[string]any, endpoints map[string]map[string]any) {
	config = maps.Clone(c.Config)
	for _, k := range []string{"Cmd", "Entrypoint", "WorkingDir", "User", "Healthcheck", "StopSignal", "Shell", "ExposedPorts", "Volumes"} {
		if reflect.DeepEqual(config[k], old.Config[k]) {
			delete(config, k)
		}
	}
	inherited, _ := old.Config["Env"].([]any)
	env, _ := config["Env"].([]any)
	config["Env"] = slices.DeleteFunc(slices.Clone(env), func(v any) bool { return slices.Contains(inherited, v) })
	was, _ := old.Config["Labels"].(map[string]any)
	has, _ := config["Labels"].(map[string]any)
	labels := map[string]any{}
	for k, v := range has {
		if was[k] != v {
			labels[k] = v
		}
	}
	if _, ok := labels[composeImage]; ok {
		labels[composeImage] = next
	}
	config["Labels"] = labels
	short := c.ID[:min(12, len(c.ID))]
	if config["Hostname"] == short {
		delete(config, "Hostname")
	}
	delete(config, "MacAddress")

	host := maps.Clone(c.HostConfig)
	binds, _ := host["Binds"].([]any)
	mounts, _ := host["Mounts"].([]any)
	covered := map[string]bool{}
	for _, b := range binds {
		if s, ok := b.(string); ok {
			if p := strings.Split(s, ":"); len(p) > 1 {
				covered[p[1]] = true
			}
		}
	}
	for _, m := range mounts {
		if m, ok := m.(map[string]any); ok {
			target, _ := m["Target"].(string)
			covered[target] = true
		}
	}
	for _, m := range c.Mounts {
		if m.Type == "volume" && !covered[m.Destination] {
			b := m.Name + ":" + m.Destination
			if !m.RW {
				b += ":ro"
			}
			binds = append(slices.Clone(binds), b)
		}
	}
	host["Binds"] = binds
	config["HostConfig"] = host

	mode, _ := host["NetworkMode"].(string)
	endpoints = map[string]map[string]any{}
	if mode == "host" || mode == "none" || strings.HasPrefix(mode, "container:") {
		return config, endpoints
	}
	for name, n := range c.NetworkSettings.Networks {
		ep := map[string]any{}
		for _, k := range []string{"IPAMConfig", "Links", "DriverOpts", "GwPriority"} {
			if n[k] != nil {
				ep[k] = n[k]
			}
		}
		aliases, _ := n["Aliases"].([]any)
		if aliases = slices.DeleteFunc(slices.Clone(aliases), func(a any) bool { return a == short }); len(aliases) > 0 {
			ep["Aliases"] = aliases
		}
		endpoints[name] = ep
	}
	return config, endpoints
}

func (h *helper) create(ctx context.Context, name string, config map[string]any, endpoints map[string]map[string]any) (string, error) {
	names := slices.Sorted(maps.Keys(endpoints))
	host, _ := config["HostConfig"].(map[string]any)
	mode, _ := host["NetworkMode"].(string)
	if i := slices.Index(names, mode); i > 0 {
		names[0], names[i] = names[i], names[0]
	}
	if len(names) > 0 {
		config["NetworkingConfig"] = map[string]any{"EndpointsConfig": map[string]any{names[0]: endpoints[names[0]]}}
	}
	var made struct {
		ID string `json:"Id"`
	}
	if err := h.call(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), config, &made); err != nil {
		return "", err
	}
	for _, n := range names[min(1, len(names)):] {
		in := map[string]any{"Container": made.ID, "EndpointConfig": endpoints[n]}
		if err := h.call(ctx, http.MethodPost, "/networks/"+url.PathEscape(n)+"/connect", in, nil); err != nil {
			return made.ID, err
		}
	}
	return made.ID, nil
}

func (h *helper) createLike(ctx context.Context, c container, name string, config map[string]any, endpoints map[string]map[string]any) (string, error) {
	made, err := h.create(ctx, name, config, endpoints)
	labels, _ := config["Labels"].(map[string]any)
	digest := c.ImageManifestDescriptor.Digest
	if err != nil || digest == "" || digest == c.Image {
		return made, err
	}
	if was, _ := c.Config["Labels"].(map[string]any); was[composeImage] != digest {
		return made, nil
	}
	n, err := h.inspect(ctx, made)
	if err != nil || n.ImageManifestDescriptor.Digest == "" {
		return made, err
	}
	labels[composeImage] = n.ImageManifestDescriptor.Digest
	if err := h.call(ctx, http.MethodDelete, "/containers/"+made+"?force=true", nil, nil); err != nil {
		return made, err
	}
	return h.create(ctx, name, config, endpoints)
}

func (h *helper) settles(ctx context.Context, id string) error {
	start := time.Now()
	for {
		c, err := h.inspect(ctx, id)
		if err != nil {
			return err
		}
		switch {
		case !c.State.Running || c.State.Restarting || c.RestartCount > 0:
			return errors.New("the new container stopped")
		case c.State.Health == nil:
			if time.Since(start) >= h.settle {
				return nil
			}
		case c.State.Health.Status == "healthy":
			return nil
		case c.State.Health.Status == "unhealthy":
			return errors.New("the new container is unhealthy")
		}
		if time.Since(start) >= h.patience {
			return errors.New("the new container did not become healthy")
		}
		time.Sleep(h.every)
	}
}

func (h *helper) replace(ctx context.Context, name string) error {
	c, err := h.inspect(ctx, name)
	if err != nil {
		return err
	}
	if !c.State.Running {
		return errors.New("the container is not running")
	}
	ref, _ := c.Config["Image"].(string)
	old, err := h.running(ctx, c.Image)
	if err != nil {
		return err
	}
	next, err := h.image(ctx, ref)
	if err != nil {
		return err
	}
	if next.ID == c.Image {
		return nil
	}
	config, endpoints := recreated(c, old, next.ID)

	if stale, err := h.inspect(ctx, name+kept); err == nil {
		if err := h.call(ctx, http.MethodDelete, "/containers/"+stale.ID+"?force=true", nil, nil); err != nil {
			return err
		}
	}
	if err := h.call(ctx, http.MethodPost, "/containers/"+c.ID+"/stop?t=10", nil, nil); err != nil {
		return err
	}
	made := ""
	err = h.call(ctx, http.MethodPost, "/containers/"+c.ID+"/rename?name="+url.QueryEscape(name+kept), nil, nil)
	if err == nil {
		made, err = h.createLike(ctx, c, name, config, endpoints)
	}
	if err == nil {
		err = h.call(ctx, http.MethodPost, "/containers/"+made+"/start", nil, nil)
	}
	if err == nil {
		err = h.settles(ctx, made)
	}
	if err != nil {
		if back := h.putBack(ctx, name, c.ID, made); back != nil {
			slog.Error("could not put the old container back", "container", name, "error", back)
			return fmt.Errorf("%w, and the old one could not be started again", err)
		}
		repo, tag := splitTag(ref)
		if keep := h.call(ctx, http.MethodPost, "/images/"+c.Image+"/tag?"+url.Values{"repo": {repo}, "tag": {tag}}.Encode(), nil, nil); keep != nil {
			slog.Warn("docker compose up would still use the new image", "image", ref, "error", keep)
		}
		return fmt.Errorf("%w, so the old one is running again", err)
	}
	if err := h.call(ctx, http.MethodDelete, "/containers/"+c.ID, nil, nil); err != nil {
		slog.Warn("could not remove the old container", "container", name+kept, "error", err)
	}
	return nil
}

func (h *helper) putBack(ctx context.Context, name, old, made string) error {
	if made != "" {
		if err := h.call(ctx, http.MethodDelete, "/containers/"+made+"?force=true", nil, nil); err != nil {
			return err
		}
	}
	if c, err := h.inspect(ctx, name); err != nil || c.ID != old {
		if err := h.call(ctx, http.MethodPost, "/containers/"+old+"/rename?name="+url.QueryEscape(name), nil, nil); err != nil {
			return err
		}
	}
	return h.call(ctx, http.MethodPost, "/containers/"+old+"/start", nil, nil)
}

func (h *helper) recover(ctx context.Context) {
	for _, it := range h.items {
		if _, err := h.inspect(ctx, it.Container); !errors.Is(err, errMissing) {
			continue
		}
		c, err := h.inspect(ctx, it.Container+kept)
		if err != nil {
			continue
		}
		if err := h.putBack(ctx, it.Container, c.ID, ""); err != nil {
			slog.Error("could not put the old container back", "container", it.Container, "error", err)
			continue
		}
		slog.Warn("an update was interrupted, so the old container is running again", "container", it.Container)
	}
}

func (h *helper) report() Report {
	h.mu.Lock()
	defer h.mu.Unlock()
	return Report{Enabled: h.updates, Busy: h.doing, Which: h.which, Items: slices.Clone(h.items)}
}

func (h *helper) claim(what, which string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.doing != "" {
		return false
	}
	h.doing, h.which = what, which
	return true
}

func (h *helper) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.doing, h.which = "", ""
}

func (h *helper) set(i int, it Item) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.items[i] = it
}

func (h *helper) check() {
	defer h.release()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	for i, it := range h.report().Items {
		next := h.look(ctx, it)
		if next.Error != "" {
			slog.Error("could not check for an update", "container", it.Container, "error", next.Error)
		}
		h.set(i, next)
	}
}

func (h *helper) update(i int) {
	defer h.release()
	time.Sleep(h.delay)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if !h.apply(ctx, i) || h.report().Items[i].ID != "manager" {
		return
	}
	items := h.report().Items
	if i := slices.IndexFunc(items, func(it Item) bool { return it.ID == self && it.State == "available" }); i >= 0 {
		h.mu.Lock()
		h.which = self
		h.mu.Unlock()
		h.apply(ctx, i)
	}
}

func (h *helper) apply(ctx context.Context, i int) bool {
	it := h.report().Items[i]
	var err error
	if it.ID == self {
		err = h.handOver(ctx)
	} else {
		err = h.replace(ctx, it.Container)
	}
	if err != nil {
		slog.Error("update failed", "container", it.Container, "error", err)
		it.State, it.Error = "failed", err.Error()
	} else {
		slog.Info("updated", "container", it.Container, "image", it.Image)
		it.State, it.Version, it.Latest, it.Error = "updated", cmp.Or(it.Latest, it.Version), "", ""
	}
	h.set(i, it)
	return err == nil
}

func (h *helper) updateRoutes(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter, code int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(h.report())
	}
	off := func(w http.ResponseWriter) bool {
		if !h.updates {
			http.Error(w, "Updates are not turned on", http.StatusNotFound)
		}
		return !h.updates
	}
	mux.HandleFunc("GET /updates", func(w http.ResponseWriter, _ *http.Request) { answer(w, http.StatusOK) })
	mux.HandleFunc("POST /updates/check", func(w http.ResponseWriter, _ *http.Request) {
		if off(w) {
			return
		}
		if !h.claim("checking", "") {
			http.Error(w, busy, http.StatusConflict)
			return
		}
		answer(w, http.StatusAccepted)
		go h.check()
	})
	mux.HandleFunc("POST /updates/{id}", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		items := h.report().Items
		i := slices.IndexFunc(items, func(it Item) bool { return it.ID == r.PathValue("id") })
		if i < 0 || items[i].State != "available" {
			http.Error(w, "Check for updates first", http.StatusConflict)
			return
		}
		if !h.claim("updating", items[i].ID) {
			http.Error(w, busy, http.StatusConflict)
			return
		}
		answer(w, http.StatusAccepted)
		go h.update(i)
	})
}
