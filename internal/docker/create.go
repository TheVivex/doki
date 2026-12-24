package docker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// cleanupTimeout ogranicza sprzątanie po kontenerze, który nie wystartował.
const cleanupTimeout = 30 * time.Second

// NewContainer opisuje kontener do utworzenia.
type NewContainer struct {
	Image   string
	Name    string   // pusta: Docker wymyśli nazwę
	Env     []string // „NAZWA=wartość”
	Network string   // pusta: domyślna sieć Dockera
}

// CreateContainer tworzy kontener, uruchamia go i zwraca jego ID. Kontener,
// którego nie dało się uruchomić, usuwa, żeby nie blokował nazwy przy
// następnej próbie.
func (c *Client) CreateContainer(ctx context.Context, n NewContainer) (string, error) {
	res, err := c.api.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:       n.Name,
		Config:     &container.Config{Image: n.Image, Env: n.Env},
		HostConfig: &container.HostConfig{NetworkMode: container.NetworkMode(n.Network)},
	})
	if err != nil {
		return "", err
	}
	if err := c.Start(ctx, res.ID); err != nil {
		// Własny limit, bo przyczyną błędu mógł być koniec czasu w ctx.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		_, removeErr := c.api.ContainerRemove(ctx, res.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		if removeErr != nil {
			err = errors.Join(err, fmt.Errorf("kontener %s został, bo nie udało się go usunąć: %w", res.ID[:min(12, len(res.ID))], removeErr))
		}
		return "", err
	}
	return res.ID, nil
}
