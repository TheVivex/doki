package docker

import (
	"context"

	"github.com/moby/moby/client"
)

// Usage to zużycie zasobów jako część tego, co kontener ma do dyspozycji: swojego
// limitu, a gdy go nie ma, całej maszyny. 1 oznacza 100%.
type Usage struct {
	CPU    float64
	Memory float64
}

// Usage mierzy zużycie zasobów kontenerów, według ID. Trwa ok. sekundy na każdą
// grupę maxParallel kontenerów. Kontener, którego nie udało się zmierzyć, np. bo
// właśnie się zatrzymał, jest pomijany, żeby nie zasłaniał wyników pozostałych.
func (c *Client) Usage(ctx context.Context, ids []string) map[string]Usage {
	measured, _ := forEach(ctx, ids, func(ctx context.Context, id string) (*Usage, error) {
		u, err := c.usage(ctx, id)
		if err != nil {
			return nil, nil
		}
		return &u, nil
	})
	out := make(map[string]Usage, len(measured))
	for id, u := range measured {
		if u != nil {
			out[id] = *u
		}
	}
	return out
}

func (c *Client) usage(ctx context.Context, id string) (Usage, error) {
	// Pomiar nie zawiera limitu procesora.
	info, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return Usage{}, err
	}
	s, err := c.Stats(ctx, id)
	if err != nil {
		return Usage{}, err
	}
	cpus := float64(s.CPUs)
	if h := info.Container.HostConfig; h != nil && cpuLimit(h.Resources) > 0 {
		cpus = cpuLimit(h.Resources)
	}
	var u Usage
	if cpus > 0 {
		u.CPU = s.CPUPercent / 100 / cpus
	}
	if s.MemoryLimit > 0 {
		u.Memory = float64(s.Memory) / float64(s.MemoryLimit)
	}
	return u, nil
}
