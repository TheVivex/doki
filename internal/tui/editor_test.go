package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"doki/internal/docker"
)

var keyE = tea.KeyPressMsg{Code: 'e', Text: "e"}

func TestEditorCommand(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := filepath.Join(dir, "edytor")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s|' \"$@\" >\"$OUT\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OUT", out)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", script+" --wait")
	cmd, err := editorCommand([]string{"/a b.yml", "/c.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); string(got) != "--wait|/a b.yml|/c.yml|" {
		t.Errorf("edytor dostał %q", got)
	}

	t.Setenv("EDITOR", "")
	t.Setenv("PATH", t.TempDir())
	if _, err := editorCommand(nil); err == nil {
		t.Error("brak edytora powinien dać błąd")
	}
}

func TestOpenComposeFile(t *testing.T) {
	t.Setenv("VISUAL", "true")
	file := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ files, wantError string }{
		{file, ""},
		{file + ",/nie/ma.yml", "nie ma pliku /nie/ma.yml"},
		{filepath.Dir(file), "nie jest zwykłym plikiem"},
		{"", "nie podaje ścieżki"},
	} {
		m := update(openCompose(t), projectsMsg{projects: []docker.Project{{Name: "sklep", ConfigFiles: tt.files}}})
		next, cmd := m.Update(keyE)
		got := ""
		for _, n := range next.(Model).notices {
			got += n.text
		}
		if (cmd != nil) != (tt.wantError == "") || !strings.Contains(got, tt.wantError) {
			t.Errorf("%q: komunikat %q, oczekiwano %q", tt.files, got, tt.wantError)
		}
	}
}

func TestEditorResult(t *testing.T) {
	p := docker.Project{Name: "sklep", Active: 1, Containers: 1}
	for _, tt := range []struct {
		name  string
		msg   editorMsg
		calls []string
	}{
		{"zmieniony", editorMsg{project: p, changed: true}, []string{"compose up sklep"}},
		{"bez zmian", editorMsg{project: p}, nil},
		{"błąd edytora", editorMsg{project: p, changed: true, err: errors.New("kod 1")}, nil},
	} {
		var calls []string
		m := openCompose(t)
		m.source = fakeSource{calls: &calls}
		next, cmd := update(m, projectsMsg{projects: []docker.Project{p}}).Update(tt.msg)
		if cmd == nil {
			t.Fatalf("%s: brak polecenia", tt.name)
		}
		cmd()
		if !slices.Equal(calls, tt.calls) {
			t.Errorf("%s: wywołania %v", tt.name, calls)
		}
		m = next.(Model)
		if got := strings.Contains(m.View().Content, "wdrażanie…"); got != (tt.calls != nil) {
			t.Errorf("%s: widać wdrażanie: %t", tt.name, got)
		}
		if tt.calls != nil {
			if _, cmd := m.Update(keyE); cmd != nil {
				t.Error("edytor otwiera się w trakcie wdrażania")
			}
		}
	}
}
