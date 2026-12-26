package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/aaronburt/traefik-manager/internal/store"
)

const (
	JSON    = "json"
	Discord = "discord"
	Ntfy    = "ntfy"
)

type Message struct {
	Status string
	Level  int
	Title  string
	Text   string
	Time   time.Time
	Panel  string
	Key    string
}

var errMuted = errors.New("muted")

var client = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (m Message) severity() string {
	return map[int]string{Warning: "warning", Critical: "critical"}[m.Level]
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func request(ctx context.Context, h store.Webhook, m Message) (*http.Request, error) {
	var body []byte
	var err error
	header := http.Header{"Content-Type": {"application/json"}, "User-Agent": {"traefik-manager"}}
	switch h.Format {
	case Discord:
		colour := map[int]int{0: 0x8fd19e, Warning: 0xe3b95c, Critical: 0xff938a}[m.Level]
		if m.Status == "test" {
			colour = 0x7cb3ff
		}
		body, err = json.Marshal(map[string]any{
			"embeds":           []map[string]any{{"title": cut(m.Title, 256), "description": cut(m.Text, 2000), "url": m.Panel, "color": colour, "timestamp": m.Time.Format(time.RFC3339)}},
			"allowed_mentions": map[string]any{"parse": []string{}},
		})
	case Ntfy:
		text := m.Text
		if text == "" {
			text = m.Title
		}
		body = []byte(cut(text, 1000))
		priority, tag := "3", "white_check_mark"
		switch {
		case m.Status == "test":
			tag = "bell"
		case m.Level == Warning:
			priority, tag = "4", "warning"
		case m.Level == Critical:
			priority, tag = "5", "rotating_light"
		}
		header.Set("Content-Type", "text/plain; charset=utf-8")
		header.Set("Title", mime.QEncoding.Encode("utf-8", cut(m.Title, 250)))
		header.Set("Priority", priority)
		header.Set("Tags", tag)
		header.Set("Click", m.Panel)
	case Push:
		if until, ok := h.Muted[m.Key]; ok && m.Time.Before(until) {
			return nil, errMuted
		}
		text := m.Text
		body, err = json.Marshal(map[string]string{"status": m.Status, "severity": m.severity(), "title": cut(m.Title, 250), "message": cut(text, 1000), "key": cut(m.Key, 500)})
		if err == nil {
			body, err = encrypt(body, h.P256dh, h.Auth)
		}
		header.Set("Content-Type", "application/octet-stream")
		header.Set("Content-Encoding", "aes128gcm")
		header.Set("TTL", "86400")
		header.Set("Urgency", "high")
	default:
		body, err = json.Marshal(struct {
			Source   string    `json:"source"`
			Status   string    `json:"status"`
			Severity string    `json:"severity,omitempty"`
			Title    string    `json:"title"`
			Message  string    `json:"message"`
			Time     time.Time `json:"time"`
			Panel    string    `json:"panel"`
		}{"traefik-manager", m.Status, m.severity(), m.Title, m.Text, m.Time, m.Panel})
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("the address is not valid")
	}
	req.Header = header
	if u := req.URL.User; u != nil {
		pw, _ := u.Password()
		req.SetBasicAuth(u.Username(), pw)
	}
	if h.Token != "" && h.Format != Discord {
		req.Header.Set("Authorization", "Bearer "+h.Token)
	}
	return req, nil
}

func Send(ctx context.Context, h store.Webhook, m Message) error {
	req, err := request(ctx, h, m)
	if errors.Is(err, errMuted) {
		return nil
	}
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			return u.Err
		}
		return errors.New("the request failed")
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("it answered %s", res.Status)
	}
	return nil
}
