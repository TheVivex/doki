package docker

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

// maxParallel ogranicza liczbę jednoczesnych zapytań o kontenery projektu.
const maxParallel = 16

// DescribeProject opisuje kontenery projektu, posortowane po usłudze i nazwie.
// Pusty wynik oznacza, że projekt nie ma już kontenerów.
func (c *Client) DescribeProject(ctx context.Context, name string) ([]Details, error) {
	ids, err := c.projectContainers(ctx, name, true)
	if err != nil {
		return nil, err
	}
	byID, err := forEach(ctx, ids, c.Describe)
	if err != nil {
		return nil, err
	}
	out := make([]Details, 0, len(byID))
	for _, d := range byID {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Details) int {
		return cmp.Or(cmp.Compare(a.Service, b.Service), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}

// ProjectStats mierzy zużycie działających kontenerów projektu, według ID.
func (c *Client) ProjectStats(ctx context.Context, name string) (map[string]Stats, error) {
	ids, err := c.projectContainers(ctx, name, false)
	if err != nil {
		return nil, err
	}
	return forEach(ctx, ids, c.Stats)
}

func (c *Client) projectContainers(ctx context.Context, name string, all bool) ([]string, error) {
	res, err := c.api.ContainerList(ctx, client.ContainerListOptions{
		All:     all,
		Filters: make(client.Filters).Add("label", labelProject+"="+name),
	})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(res.Items))
	for _, s := range res.Items {
		ids = append(ids, s.ID)
	}
	return ids, nil
}

// forEach pyta równolegle o każdy kontener. Pomija te, które zniknęły po
// pobraniu listy; inny błąd przerywa całość.
func forEach[T any](ctx context.Context, ids []string, get func(context.Context, string) (T, error)) (map[string]T, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		out   = map[string]T{}
		slots = make(chan struct{}, maxParallel)
	)
	for _, id := range ids {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			v, err := get(ctx, id)

			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				out[id] = v
			case !errdefs.IsNotFound(err) && first == nil:
				first = err
				cancel()
			}
		})
	}
	wg.Wait()
	return out, first
}
