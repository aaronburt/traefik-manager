package history

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"
)

const points = 120

type Sum struct {
	Requests float64 `json:"requests"`
	Errors   float64 `json:"errors"`
}

type Total struct {
	Sum
	Slow    *int `json:"slow"`
	Typical *int `json:"typical"`
}

type Graph struct {
	From     int64          `json:"from"`
	To       int64          `json:"to"`
	Step     int64          `json:"step"`
	Requests []*float64     `json:"requests"`
	Errors   []*float64     `json:"errors"`
	Slow     []*int         `json:"slow"`
	Typical  []*int         `json:"typical"`
	Down     []int          `json:"down,omitempty"`
	Total    Total          `json:"total"`
	Routes   map[string]Sum `json:"routes,omitempty"`
}

func pace(d time.Duration) (step time.Duration, recorded bool) {
	least, unit := 30*time.Second, scrape*time.Second
	if recorded = d >= 9*time.Hour; recorded {
		unit = 5 * time.Minute
	}
	n := (d/points + unit/2) / unit
	return max(least, n*unit), recorded
}

func quantile(q float64, buckets map[float64]float64) *int {
	total := buckets[math.Inf(1)]
	if total < 1e-9 {
		return nil
	}
	les := make([]float64, 0, len(buckets))
	for le := range buckets {
		les = append(les, le)
	}
	slices.Sort(les)
	rank, low, below := q*total, 0.0, 0.0
	for _, le := range les {
		n := max(buckets[le], below)
		if n >= rank || math.IsInf(le, 1) {
			v := low
			if !math.IsInf(le, 1) && n > below {
				v = low + (le-low)*(rank-below)/(n-below)
			}
			ms := int(math.Round(v * 1000))
			return &ms
		}
		low, below = le, n
	}
	return nil
}

func (r *Reader) Graph(ctx context.Context, route, svc string, from, to time.Time) (*Graph, error) {
	step, recorded := pace(to.Sub(from))
	n := max(1, int(math.Ceil(float64(to.Sub(from))/float64(step)-0.01)))
	if n > 4*points {
		return nil, fmt.Errorf("too many points")
	}
	first := to.Add(-time.Duration(n-1) * step)
	out := &Graph{From: first.Add(-step).Unix(), To: to.Unix(), Step: int64(step.Seconds()),
		Requests: make([]*float64, n), Errors: make([]*float64, n), Slow: make([]*int, n), Typical: make([]*int, n)}

	pick, five := `router=~".+"`, `,code=~"5.."`
	if route != "" {
		pick = "router=" + strconv.Quote(route+"@file")
	}
	wide := step + scrape*time.Second
	raw := func(metric, more, by string) string {
		return fmt.Sprintf("sum by (%s) (increase(%s{%s%s}[%s])) * %g", by, metric, pick, more, span(wide), step.Seconds()/wide.Seconds())
	}
	all := raw("traefik_router_requests_total", "", "router")
	bad := raw("traefik_router_requests_total", five, "router")
	took := raw("traefik_router_request_duration_seconds_bucket", "", "le")
	if recorded {
		old := func(name, by string) string {
			return fmt.Sprintf("sum by (%s) (sum_over_time(manager:%s:5m{%s}[%s]))", by, name, pick, span(step))
		}
		all, bad, took = old("requests", "router"), old("errors", "router"), old("durations", "le")
	}
	asks := []string{all, bad, took, fmt.Sprintf(`count_over_time(up{job="traefik"}[%s])`, span(wide))}
	if svc != "" {
		asks = append(asks, fmt.Sprintf("max_over_time(manager:servers_down{service=%s}[%s])", service(svc), span(wide)))
	}
	sumsOf := []string{}
	if !recorded {
		whole := span(to.Sub(from))
		for _, more := range []string{"", five} {
			all := fmt.Sprintf("traefik_router_requests_total{%s%s}[%s]", pick, more, whole)
			sumsOf = append(sumsOf, fmt.Sprintf("sum by (router) ((max_over_time(%[1]s) - min_over_time(%[1]s)) unless (resets(%[1]s) > 0) or increase(%[1]s))", all))
		}
	}
	got, errs := make([][]series, len(asks)+len(sumsOf)), make([]error, len(asks)+len(sumsOf))
	var wait sync.WaitGroup
	for i, q := range asks {
		wait.Go(func() { got[i], errs[i] = r.over(ctx, q, first, to, step) })
	}
	for i, q := range sumsOf {
		wait.Go(func() { got[len(asks)+i], errs[len(asks)+i] = r.now(ctx, q, to) })
	}
	wait.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	each := func(list []series, fn func(s series, i int, v float64)) {
		for _, s := range list {
			for _, p := range s.Values {
				i := int((p.at - first.Unix() + out.Step/2) / out.Step)
				if i >= 0 && i < n && !math.IsNaN(p.v) {
					fn(s, i, p.v)
				}
			}
		}
	}
	each(got[3], func(_ series, i int, v float64) {
		if v > 0 {
			out.Requests[i], out.Errors[i] = new(float64), new(float64)
		}
	})
	sums := map[string]*Sum{}
	sum := func(s series) *Sum {
		name := bare(s.Metric["router"])
		if sums[name] == nil {
			sums[name] = &Sum{}
		}
		return sums[name]
	}
	put := func(to []*float64, i int, v float64) {
		if to[i] == nil {
			to[i] = new(float64)
		}
		*to[i] += v
	}
	each(got[0], func(s series, i int, v float64) {
		put(out.Requests, i, v)
		if recorded {
			sum(s).Requests += v
		}
	})
	each(got[1], func(s series, i int, v float64) {
		put(out.Errors, i, v)
		if recorded {
			sum(s).Errors += v
		}
	})
	for i, to := range []func(*Sum, float64){func(x *Sum, v float64) { x.Requests += v }, func(x *Sum, v float64) { x.Errors += v }} {
		if recorded {
			break
		}
		for _, s := range got[len(asks)+i] {
			if s.Value != nil && !math.IsNaN(s.Value.v) {
				to(sum(s), s.Value.v)
			}
		}
	}
	for _, x := range sums {
		x.Requests = round(x.Requests)
		x.Errors = min(x.Requests, round(x.Errors))
		out.Total.Requests += x.Requests
		out.Total.Errors += x.Errors
	}
	buckets, whole := make([]map[float64]float64, n), map[float64]float64{}
	each(got[2], func(s series, i int, v float64) {
		le, err := strconv.ParseFloat(s.Metric["le"], 64)
		if err != nil {
			return
		}
		if buckets[i] == nil {
			buckets[i] = map[float64]float64{}
		}
		buckets[i][le] += v
		whole[le] += v
	})
	for i, b := range buckets {
		out.Slow[i], out.Typical[i] = quantile(.95, b), quantile(.5, b)
	}
	out.Total.Slow, out.Total.Typical = quantile(.95, whole), quantile(.5, whole)
	if svc != "" {
		out.Down = make([]int, n)
		each(got[4], func(_ series, i int, v float64) { out.Down[i] = int(v) })
	}
	if route == "" {
		out.Routes = map[string]Sum{}
		for name, s := range sums {
			if s.Requests > 0 {
				out.Routes[name] = *s
			}
		}
	}
	for i := range n {
		if out.Requests[i] != nil {
			*out.Requests[i] = math.Round(*out.Requests[i]*100) / 100
		}
		if out.Errors[i] != nil {
			*out.Errors[i] = math.Round(*out.Errors[i]*100) / 100
		}
	}
	return out, nil
}

func round(v float64) float64 { return math.Round(v) }
