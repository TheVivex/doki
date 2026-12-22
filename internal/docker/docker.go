// Package docker udostępnia aplikacji dane z Docker Engine.
package docker

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// Container opisuje kontener w postaci potrzebnej interfejsowi.
type Container struct {
	ID     string
	Name   string
	Image  string
	Status string
	Ports  string
	// Active: kontener działa, jest wstrzymany lub się restartuje,
	// czyli można go zatrzymać. Pozostałe można uruchomić.
	Active bool
	// Project to nazwa projektu Compose, pusta dla pozostałych kontenerów.
	Project string
}

// Client komunikuje się z Docker Engine.
type Client struct {
	api *client.Client
}

// New tworzy klienta na podstawie zmiennych środowiskowych (DOCKER_HOST itd.).
// Połączenie jest nawiązywane dopiero przy pierwszym zapytaniu.
func New() (*Client, error) {
	api, err := client.New(client.FromEnv)
	if err != nil {
		return nil, fmt.Errorf("konfiguracja klienta Dockera: %w", err)
	}
	return &Client{api: api}, nil
}

// Close zwalnia połączenia klienta.
func (c *Client) Close() error {
	return c.api.Close()
}

// Containers zwraca wszystkie kontenery: najpierw aktywne, potem zatrzymane,
// w obu grupach po nazwie.
func (c *Client) Containers(ctx context.Context) ([]Container, error) {
	res, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}

	out := make([]Container, 0, len(res.Items))
	for _, s := range res.Items {
		out = append(out, Container{
			ID:      s.ID,
			Name:    containerName(s.Names),
			Image:   s.Image,
			Status:  s.Status,
			Ports:   formatPorts(s.Ports),
			Active:  isActive(s.State),
			Project: s.Labels[labelProject],
		})
	}
	slices.SortFunc(out, func(a, b Container) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Start uruchamia kontener.
func (c *Client) Start(ctx context.Context, id string) error {
	_, err := c.api.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}

// Stop zatrzymuje kontener. Docker daje mu czas na zakończenie (domyślnie 10 s),
// a potem go zabija; wywołanie czeka na wynik.
func (c *Client) Stop(ctx context.Context, id string) error {
	_, err := c.api.ContainerStop(ctx, id, client.ContainerStopOptions{})
	return err
}

// Restart zatrzymuje kontener tak jak Stop i uruchamia go ponownie.
func (c *Client) Restart(ctx context.Context, id string) error {
	_, err := c.api.ContainerRestart(ctx, id, client.ContainerRestartOptions{})
	return err
}

// Remove usuwa zatrzymany kontener. Wolumeny zostają, także anonimowe.
func (c *Client) Remove(ctx context.Context, id string) error {
	_, err := c.api.ContainerRemove(ctx, id, client.ContainerRemoveOptions{})
	return err
}

func isActive(s container.ContainerState) bool {
	switch s {
	case container.StateRunning, container.StatePaused, container.StateRestarting:
		return true
	}
	return false
}

// containerName wybiera własną nazwę kontenera. API poprzedza nazwy ukośnikiem,
// a aliasy z dawnych linków mają postać "/inny/alias".
func containerName(names []string) string {
	for _, n := range names {
		if n = strings.TrimPrefix(n, "/"); !strings.Contains(n, "/") {
			return n
		}
	}
	return ""
}

func formatPorts(ports []container.PortSummary) string {
	ports = slices.Clone(ports)
	slices.SortFunc(ports, func(a, b container.PortSummary) int {
		return cmp.Or(
			cmp.Compare(a.PrivatePort, b.PrivatePort),
			cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.PublicPort, b.PublicPort),
			a.IP.Compare(b.IP),
		)
	})

	var out []string
	for _, p := range ports {
		s := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		if p.PublicPort != 0 {
			host := strconv.Itoa(int(p.PublicPort))
			// Adres pokazujemy tylko, gdy port nie jest wystawiony na wszystkich interfejsach.
			if p.IP.IsValid() && !p.IP.IsUnspecified() {
				host = net.JoinHostPort(p.IP.String(), host)
			}
			s = host + "→" + s
		}
		// Ten sam port bywa zgłaszany osobno dla IPv4 i IPv6.
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}
