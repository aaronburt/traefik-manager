package history

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"
)

const (
	Days     = 90
	hourly   = time.Hour
	lost     = 5 * time.Minute
	outages  = 200
	partials = 300
)

type hour struct{ seen, up float64 }

type Uptime struct {
	Day   *float64 `json:"day"`
	Week  *float64 `json:"week"`
	Month *float64 `json:"month"`
	Whole *float64 `json:"whole"`
	Days  []*int   `json:"days"`
}

type Outage struct {
	Server string `json:"server"`
	From   int64  `json:"from"`
	To     int64  `json:"to,omitempty"`
}

func (r *Reader) fill(ctx context.Context) (map[string]map[int64]hour, error) {
	r.filling.Lock()
	defer r.filling.Unlock()
	now := r.Now()
	if now.Unix()-r.filled < scrape {
		return r.hours, nil
	}
	end := now.Truncate(hourly).Add(hourly)
	first := end.Add(-(Days + 1) * 24 * hourly)
	from := first
	if r.filled > 0 {
		from = time.Unix(r.filled, 0).Truncate(hourly).Add(hourly)
	}
	hours := map[string]map[int64]hour{}
	for s, l := range r.hours {
		kept := maps.Clone(l)
		maps.DeleteFunc(kept, func(at int64, _ hour) bool { return at < first.Unix() })
		if len(kept) > 0 {
			hours[s] = kept
		}
	}
	each := func(fn string, set func(h *hour, v float64)) error {
		var whole []series
		if last := end.Add(-hourly); !from.After(last) {
			var err error
			if whole, err = r.over(ctx, fn+"(manager:service_up[1h])", from, last, hourly); err != nil {
				return err
			}
		}
		part, err := r.now(ctx, fmt.Sprintf("%s(manager:service_up[%s])", fn, span(max(scrape*time.Second, now.Sub(end.Add(-hourly))))), now)
		if err != nil {
			return err
		}
		put := func(s series, at int64, v float64) {
			name := bare(s.Metric["service"])
			if hours[name] == nil {
				hours[name] = map[int64]hour{}
			}
			h := hours[name][at]
			set(&h, v)
			hours[name][at] = h
		}
		for _, s := range whole {
			for _, p := range s.Values {
				put(s, p.at-3600, p.v)
			}
		}
		for _, s := range part {
			if s.Value != nil {
				put(s, end.Add(-hourly).Unix(), s.Value.v)
			}
		}
		return nil
	}
	if err := each("count_over_time", func(h *hour, v float64) { h.seen = v }); err != nil {
		return nil, err
	}
	if err := each("sum_over_time", func(h *hour, v float64) { h.up = v }); err != nil {
		return nil, err
	}
	r.hours, r.filled = hours, now.Unix()
	return hours, nil
}

func (r *Reader) Uptimes(ctx context.Context, zone *time.Location) (map[string]Uptime, error) {
	hours, err := r.fill(ctx)
	if err != nil {
		return nil, err
	}
	now := r.Now().In(zone)
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	today := day(now)
	out := map[string]Uptime{}
	for name, l := range hours {
		u := Uptime{Days: make([]*int, Days)}
		seen, up, each := [4]float64{}, [4]float64{}, [Days]hour{}
		for at, h := range l {
			for i, d := range []int{1, 7, 30, Days} {
				if at+3600 > now.Add(-time.Duration(d)*24*hourly).Unix() {
					seen[i], up[i] = seen[i]+h.seen, up[i]+h.up
				}
			}
			if back := int(today.Sub(day(time.Unix(at, 0).In(zone))).Hours() / 24); back >= 0 && back < Days {
				x := &each[Days-1-back]
				x.seen, x.up = x.seen+h.seen, x.up+h.up
			}
		}
		for i, to := range []**float64{&u.Day, &u.Week, &u.Month, &u.Whole} {
			if seen[i] > 0 {
				v := 100 * up[i] / seen[i]
				*to = &v
			}
		}
		for i, h := range each {
			if h.seen > 0 {
				down := int((h.seen - h.up) * scrape)
				u.Days[i] = &down
			}
		}
		out[name] = u
	}
	return out, nil
}

func (r *Reader) Outages(ctx context.Context, svc string) ([]Outage, error) {
	now := r.Now()
	end := now.Truncate(hourly).Add(hourly)
	first := end.Add(-Days * 24 * hourly)
	pick := fmt.Sprintf("traefik_service_server_up{service=%s}", service(svc))
	list, err := r.over(ctx, fmt.Sprintf("avg_over_time(%s[1h])", pick), first, end, hourly)
	if err != nil {
		return nil, err
	}
	down, part := map[int64]bool{}, map[int64]bool{}
	marks := map[string][]point{}
	for _, s := range list {
		for _, p := range s.Values {
			if p.v < 1 {
				down[p.at] = true
			}
			if p.v > 0 && p.v < 1 {
				part[p.at] = true
				part[p.at+3600] = true
			}
		}
	}
	for at := range down {
		if !down[at-3600] {
			part[at] = true
		}
		if !down[at+3600] {
			part[at] = true
			part[at+3600] = true
		}
	}
	for _, s := range list {
		for _, p := range s.Values {
			if p.v == 0 && !part[p.at] {
				marks[s.Metric["url"]] = append(marks[s.Metric["url"]], point{p.at - 3600 + 1, 0}, point{p.at, 0})
			}
		}
	}
	look := slices.Sorted(maps.Keys(part))
	cutoff := int64(0)
	if len(look) > partials {
		look = look[len(look)-partials:]
		cutoff = look[0] - 3600
	}
	for i := 0; i < len(look); {
		j := i
		for j+1 < len(look) && look[j+1] == look[j]+3600 && j-i < 24 {
			j++
		}
		got, err := r.now(ctx, fmt.Sprintf("%s[%dh]", pick, j-i+1), time.Unix(look[j], 0))
		if err != nil {
			return nil, err
		}
		for _, s := range got {
			marks[s.Metric["url"]] = append(marks[s.Metric["url"]], s.Values...)
		}
		i = j + 1
	}
	out := []Outage{}
	for server, l := range marks {
		l = slices.DeleteFunc(l, func(p point) bool { return p.at < cutoff })
		out = append(out, spells(server, l, now.Unix())...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From > out[j].From
		}
		return out[i].Server < out[j].Server
	})
	return out[:min(len(out), outages)], nil
}

func spells(server string, l []point, now int64) []Outage {
	slices.SortFunc(l, func(a, b point) int { return int(a.at - b.at) })
	var out []Outage
	from, last := int64(0), int64(0)
	for _, p := range l {
		switch {
		case p.v == 0 && from == 0:
			from, last = p.at, p.at
		case p.v == 0:
			last = p.at
		case from > 0:
			to := p.at
			if to-last > int64(lost.Seconds()) {
				to = last
			}
			out = append(out, Outage{server, from, max(to, from+scrape)})
			from = 0
		}
	}
	if from > 0 {
		o := Outage{Server: server, From: from, To: last + scrape}
		if now-last <= int64(lost.Seconds()) {
			o.To = 0
		}
		out = append(out, o)
	}
	return out
}
