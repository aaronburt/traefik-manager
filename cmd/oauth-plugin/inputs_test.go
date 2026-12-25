package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestReleaseInputsCoverEveryPackage(t *testing.T) {
	list, err := os.ReadFile("../../.github/oauth-inputs")
	if err != nil {
		t.Fatal(err)
	}
	inputs := strings.Fields(string(list))
	out, err := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if .Main}}{{$.ImportPath}} {{.Path}}{{end}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		dir := strings.TrimPrefix(fields[0], fields[1]+"/")
		if !slices.Contains(inputs, dir) {
			t.Errorf("add %s to .github/oauth-inputs", dir)
		}
	}
}
