package docker

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestProjects(t *testing.T) {
	c := newTestClient(t, map[string]string{"/containers/json": `[
		{"Id":"1","State":"running","Labels":{"com.docker.compose.project":"sklep","com.docker.compose.service":"web","com.docker.compose.project.config_files":"/srv/sklep/compose.yml","com.docker.compose.project.working_dir":"/srv/sklep","com.docker.compose.project.environment_file":"/srv/prod.env"}},
		{"Id":"2","State":"exited","Labels":{"com.docker.compose.project":"sklep","com.docker.compose.service":"db","com.docker.compose.project.config_files":"/srv/sklep/compose.yml"}},
		{"Id":"3","State":"running","Labels":{"com.docker.compose.project":"sklep","com.docker.compose.service":"web"}},
		{"Id":"4","State":"exited","Labels":{"com.docker.compose.project":"blog","com.docker.compose.service":"app"}},
		{"Id":"5","State":"running","Labels":{}}
	]`})
	got, err := c.Projects(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []Project{
		{Name: "blog", Services: []string{"app"}, Containers: 1},
		{Name: "sklep", Services: []string{"db", "web"}, Containers: 3, Active: 2, ConfigFiles: "/srv/sklep/compose.yml", WorkingDir: "/srv/sklep", EnvFiles: "/srv/prod.env"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}

func TestComposeCommand(t *testing.T) {
	c := newTestClient(t, nil)
	t.Setenv("COMPOSE_FILE", "/inny/compose.yml")
	cmd := c.composeCommand(t.Context(), "sklep", "down")
	want := []string{"docker", "--host", c.api.DaemonHost(), "compose", "--progress", "quiet", "--project-name", "sklep", "down"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("polecenie %q", cmd.Args)
	}
	if cmd.Dir != "/" || slices.Contains(cmd.Env, "COMPOSE_FILE=/inny/compose.yml") {
		t.Error("polecenie zależy od katalogu lub zmiennych użytkownika")
	}
}

func TestApplyCommand(t *testing.T) {
	c := newTestClient(t, nil)
	p := Project{Name: "sklep", Active: 1, ConfigFiles: "/a.yml,/b.yml", WorkingDir: "/srv", EnvFiles: "/prod.env"}
	want := "--project-name sklep --file /a.yml --file /b.yml --env-file /prod.env --project-directory /srv up --detach"
	if got := strings.Join(c.applyCommand(t.Context(), p).Args, " "); !strings.HasSuffix(got, want) {
		t.Errorf("polecenie %q", got)
	}
	p.Active = 0
	if got := strings.Join(c.applyCommand(t.Context(), p).Args, " "); !strings.HasSuffix(got, "up --no-start") {
		t.Errorf("zatrzymany projekt: %q", got)
	}
}

func TestResetProject(t *testing.T) {
	p := Project{Name: "sklep", ConfigFiles: "/a.yml", WorkingDir: "/srv"}
	for _, tt := range []struct {
		fail    string // polecenie, które ma się nie udać
		want    []string
		wantErr string
	}{
		{"", []string{"config", "down", "up"}, ""},
		{"config", []string{"config"}, "powód"},
		{"down", []string{"config", "down"}, "powód"},
		{"up", []string{"config", "down", "up"}, "down się udał, ale up nie (pliki: /a.yml): powód"},
	} {
		dir := t.TempDir()
		script := `#!/bin/sh
for a; do case $a in config|down|up)
	echo "$a" >>"$OUT"
	if [ "$a" = "$FAIL" ]; then echo powód >&2; exit 1; fi
esac; done
`
		if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out")
		t.Setenv("PATH", dir)
		t.Setenv("OUT", out)
		t.Setenv("FAIL", tt.fail)

		got := ""
		if err := newTestClient(t, nil).ResetProject(t.Context(), p); err != nil {
			got = err.Error()
		}
		if got != tt.wantErr {
			t.Errorf("błąd %q, oczekiwano %q", got, tt.wantErr)
		}
		data, _ := os.ReadFile(out)
		if calls := strings.Fields(string(data)); !slices.Equal(calls, tt.want) {
			t.Errorf("polecenia %v, oczekiwano %v", calls, tt.want)
		}
	}
}

func TestRunComposeError(t *testing.T) {
	err := runCompose(exec.Command("sh", "-c", "echo ostrzeżenie >&2; echo powód >&2; exit 1"))
	if err == nil || err.Error() != "powód" {
		t.Errorf("błąd %v", err)
	}
	if err := runCompose(exec.Command("sh", "-c", "exit 3")); err == nil {
		t.Error("brak błędu przy pustym stderr")
	}
}
