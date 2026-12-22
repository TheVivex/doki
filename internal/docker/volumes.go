package docker

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// Volume to wolumen Dockera.
type Volume struct {
	Name    string
	Project string // projekt Compose, pusty dla pozostałych
	Created time.Time
	UsedBy  []string // nazwy kontenerów, razem z zatrzymanymi
}

// Volumes zwraca wolumeny posortowane po nazwie.
func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	res, err := c.api.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return nil, err
	}
	containers, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	usedBy := map[string][]string{}
	for _, s := range containers.Items {
		name := containerName(s.Names)
		for _, m := range s.Mounts {
			// Kontener może podpinać ten sam wolumen w kilku miejscach.
			if m.Type == mount.TypeVolume && !slices.Contains(usedBy[m.Name], name) {
				usedBy[m.Name] = append(usedBy[m.Name], name)
			}
		}
	}

	out := make([]Volume, 0, len(res.Items))
	for _, v := range res.Items {
		names := usedBy[v.Name]
		slices.Sort(names)
		out = append(out, Volume{
			Name:    v.Name,
			Project: v.Labels[labelProject],
			Created: parseTime(v.CreatedAt),
			UsedBy:  names,
		})
	}
	slices.SortFunc(out, func(a, b Volume) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

// RemoveVolume usuwa wolumen z danymi. Docker odmawia, gdy używa go kontener.
func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	_, err := c.api.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	return err
}
