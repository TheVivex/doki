package docker

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// Etykiety, którymi docker compose oznacza swoje kontenery.
const (
	labelProject     = "com.docker.compose.project"
	labelService     = "com.docker.compose.service"
	labelConfigFiles = "com.docker.compose.project.config_files"
	labelWorkingDir  = "com.docker.compose.project.working_dir"
	labelEnvFile     = "com.docker.compose.project.environment_file"
)

// Project to projekt docker compose.
type Project struct {
	Name        string
	Services    []string // bez powtórzeń, po nazwie
	Containers  int
	Active      int    // ile z kontenerów działa
	ConfigFiles string // ścieżki rozdzielone przecinkami
	WorkingDir  string
	EnvFiles    string // pliki podane przez --env-file, rozdzielone przecinkami
}

// Projects zwraca projekty docker compose posortowane po nazwie. Docker nie
// przechowuje listy projektów, więc widać tylko te, które mają kontenery.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	res, err := c.api.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", labelProject),
	})
	if err != nil {
		return nil, err
	}
	return groupProjects(res.Items), nil
}

func groupProjects(containers []container.Summary) []Project {
	byName := map[string]*Project{}
	for _, s := range containers {
		name := s.Labels[labelProject]
		if name == "" {
			continue
		}
		p := byName[name]
		if p == nil {
			p = &Project{Name: name}
			byName[name] = p
		}
		p.Containers++
		if isActive(s.State) {
			p.Active++
		}
		if service := s.Labels[labelService]; service != "" && !slices.Contains(p.Services, service) {
			p.Services = append(p.Services, service)
		}
		if p.ConfigFiles == "" {
			p.ConfigFiles = oneLine(s.Labels[labelConfigFiles])
			p.WorkingDir = oneLine(s.Labels[labelWorkingDir])
			p.EnvFiles = oneLine(s.Labels[labelEnvFile])
		}
	}

	out := make([]Project, 0, len(byName))
	for _, p := range byName {
		slices.Sort(p.Services)
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Project) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// StartProject uruchamia istniejące kontenery projektu.
func (c *Client) StartProject(ctx context.Context, name string) error {
	return runCompose(c.composeCommand(ctx, name, "start"))
}

// StopProject zatrzymuje kontenery projektu.
func (c *Client) StopProject(ctx context.Context, name string) error {
	return runCompose(c.composeCommand(ctx, name, "stop"))
}

// RestartProject restartuje kontenery projektu, uruchamiając też zatrzymane.
func (c *Client) RestartProject(ctx context.Context, name string) error {
	return runCompose(c.composeCommand(ctx, name, "restart"))
}

// DownProject usuwa kontenery i sieci projektu. Wolumeny zostają.
func (c *Client) DownProject(ctx context.Context, name string) error {
	return runCompose(c.composeCommand(ctx, name, "down"))
}

// ApplyProject wdraża plik compose: tworzy od nowa tylko te kontenery, których
// konfiguracja się zmieniła. Zatrzymanego projektu nie uruchamia. Błędny plik
// compose odrzuca, zanim ruszy cokolwiek.
func (c *Client) ApplyProject(ctx context.Context, p Project) error {
	return runCompose(c.applyCommand(ctx, p))
}

// ResetProject usuwa kontenery i sieci projektu, po czym tworzy je od nowa
// z pliku compose i uruchamia. Wolumeny zostają. Po down projekt znika z listy,
// więc błędny plik trzeba odrzucić, zanim cokolwiek zostanie usunięte.
func (c *Client) ResetProject(ctx context.Context, p Project) error {
	if err := runCompose(c.fileCommand(ctx, p, "config", "--quiet")); err != nil {
		return err
	}
	if err := c.DownProject(ctx, p.Name); err != nil {
		return err
	}
	if err := runCompose(c.fileCommand(ctx, p, "up", "--detach")); err != nil {
		return fmt.Errorf("down się udał, ale up nie (pliki: %s): %w", p.ConfigFiles, err)
	}
	return nil
}

func (c *Client) applyCommand(ctx context.Context, p Project) *exec.Cmd {
	mode := "--detach"
	if p.Active == 0 {
		mode = "--no-start"
	}
	return c.fileCommand(ctx, p, "up", mode)
}

// fileCommand wskazuje projekt plikami compose, z których powstał.
func (c *Client) fileCommand(ctx context.Context, p Project, args ...string) *exec.Cmd {
	var flags []string
	for _, f := range splitPaths(p.ConfigFiles) {
		flags = append(flags, "--file", f)
	}
	for _, f := range splitPaths(p.EnvFiles) {
		flags = append(flags, "--env-file", f)
	}
	if p.WorkingDir != "" {
		flags = append(flags, "--project-directory", p.WorkingDir)
	}
	return c.composeCommand(ctx, p.Name, append(flags, args...)...)
}

func splitPaths(paths string) []string {
	return slices.DeleteFunc(strings.Split(paths, ","), func(p string) bool { return p == "" })
}

// composeCommand wskazuje projekt nazwą. Bez --file compose odtwarza go
// z etykiet kontenerów, więc działa to także bez pliku compose.
func (c *Client) composeCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", append([]string{"--host", c.api.DaemonHost(),
		"compose", "--progress", "quiet", "--project-name", name}, args...)...)
	// Plik compose z bieżącego katalogu albo ze zmiennych COMPOSE_* opisywałby
	// inny projekt, a compose wziąłby go pod uwagę.
	cmd.Dir = "/"
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "COMPOSE_")
	})
	cmd.Env = append(cmd.Env, "DOCKER_CLI_HINTS=false")
	return cmd
}

func runCompose(cmd *exec.Cmd) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	// Powód jest w ostatniej linii, wcześniej mogą być ostrzeżenia.
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if text := oneLine(lines[len(lines)-1]); text != "" {
		return errors.New(text)
	}
	return err
}
