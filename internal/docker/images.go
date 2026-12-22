package docker

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"
)

const none = "<none>"

// Image to obraz pod jedną nazwą. Obraz z kilkoma tagami występuje kilka razy,
// tak jak w docker images.
type Image struct {
	ID         string // bez przedrostka algorytmu
	Repository string
	Tag        string
	Size       int64
	Created    time.Time
	Containers int // ile kontenerów go używa, razem z zatrzymanymi
}

// Images zwraca lokalne obrazy posortowane po nazwie, nienazwane na końcu.
func (c *Client) Images(ctx context.Context) ([]Image, error) {
	res, err := c.api.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, err
	}

	// Liczymy sami, bo pole Containers na liście obrazów może być
	// nieobliczone (-1), zależnie od wersji Dockera.
	containers, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	used := map[string]int{}
	for _, s := range containers.Items {
		used[s.ImageID]++
	}

	var out []Image
	for _, s := range res.Items {
		for _, name := range imageNames(s) {
			img := Image{
				ID:         s.ID[strings.IndexByte(s.ID, ':')+1:],
				Repository: name[0],
				Tag:        name[1],
				Size:       s.Size,
				Containers: used[s.ID],
			}
			if s.Created > 0 {
				img.Created = time.Unix(s.Created, 0)
			}
			out = append(out, img)
		}
	}
	slices.SortFunc(out, func(a, b Image) int {
		if (a.Repository == none) != (b.Repository == none) {
			if a.Repository == none {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.Repository, b.Repository), cmp.Compare(a.Tag, b.Tag), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Ref to nazwa obrazu, a dla obrazu bez tagu jego ID.
func (i Image) Ref() string {
	if i.Repository == none || i.Tag == none {
		return "sha256:" + i.ID
	}
	return i.Repository + ":" + i.Tag
}

// RemoveImage usuwa nazwę obrazu, a razem z ostatnią nazwą sam obraz.
// Docker odmawia, gdy obrazu używa jakiś kontener.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	_, err := c.api.ImageRemove(ctx, ref, client.ImageRemoveOptions{PruneChildren: true})
	return err
}

// imageNames zwraca pary repozytorium i tag, zawsze co najmniej jedną.
func imageNames(s image.Summary) [][2]string {
	var out [][2]string
	for _, ref := range s.RepoTags {
		// Dwukropek może też oddzielać port rejestru, ale tag jest zawsze na końcu.
		if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') {
			out = append(out, [2]string{ref[:i], ref[i+1:]})
		} else {
			out = append(out, [2]string{ref, none})
		}
	}
	if len(out) > 0 {
		return out
	}
	// Obraz bez tagu, np. po pobraniu nowszej wersji, może mieć jeszcze repozytorium.
	for _, digest := range s.RepoDigests {
		repo, _, _ := strings.Cut(digest, "@")
		if name := [2]string{repo, none}; !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		out = append(out, [2]string{none, none})
	}
	return out
}
