package counts

import (
	"bytes"
	"errors"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

const block = "metrics:\n  prometheus:\n    addRoutersLabels: true\n    buckets: [0.01, 0.03, 0.1, 0.3, 1, 3, 10]\n"

func read(b []byte) (map[string]any, error) {
	out := map[string]any{}
	d := yaml.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&out); err != nil {
		return nil, errors.New("Traefik's main config file is not valid YAML")
	}
	var more any
	if d.Decode(&more) == nil {
		return nil, errors.New("Traefik's main config file holds more than one document")
	}
	return out, nil
}

func key(m map[string]any, name string) (any, bool) {
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

func Enabled(b []byte) bool {
	m, err := read(b)
	if err != nil {
		return false
	}
	metrics, _ := key(m, "metrics")
	x, _ := metrics.(map[string]any)
	prometheus, _ := key(x, "prometheus")
	p, _ := prometheus.(map[string]any)
	on, _ := key(p, "addRoutersLabels")
	return on == true
}

func Enable(b []byte) ([]byte, error) {
	return add(b, "metrics", block, Enabled, "Traefik's main config file already has a metrics section, so the manager leaves it alone. Add addRoutersLabels: true under metrics.prometheus yourself")
}

func add(b []byte, section, lines string, took func([]byte) bool, taken string) ([]byte, error) {
	before, err := read(b)
	if err != nil {
		return nil, err
	}
	if _, ok := key(before, section); ok {
		return nil, errors.New(taken)
	}
	out := bytes.Clone(b)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	if bytes.Contains(b, []byte("\r\n")) {
		out = append(out, "\r\n"+strings.ReplaceAll(lines, "\n", "\r\n")...)
	} else {
		out = append(out, "\n"+lines...)
	}
	after, err := read(out)
	if err == nil {
		for k := range after {
			if strings.EqualFold(k, section) {
				delete(after, k)
			}
		}
		if !took(out) || !reflect.DeepEqual(before, after) {
			err = errors.New("changed")
		}
	}
	if err != nil {
		return nil, errors.New("the manager can't add the lines to this file safely. Add them yourself")
	}
	return out, nil
}
