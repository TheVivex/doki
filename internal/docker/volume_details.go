package docker

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// VolumeDetails to konfiguracja wolumenu i kontenery, które go podpinają.
type VolumeDetails struct {
	Name       string
	Driver     string
	Scope      string
	Mountpoint string
	Project    string
	Created    time.Time
	Options    []string // „klucz=wartość”, z ukrytymi hasłami
	Labels     []string // „klucz=wartość”, bez etykiet Compose
	Users      []VolumeUser
}

// VolumeUser to jedno podpięcie wolumenu do kontenera.
type VolumeUser struct {
	Container   string
	Status      string
	Destination string
	ReadOnly    bool
}

// DescribeVolume zwraca konfigurację wolumenu. Rozmiar podaje osobno VolumeSize.
func (c *Client) DescribeVolume(ctx context.Context, name string) (VolumeDetails, error) {
	res, err := c.api.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		return VolumeDetails{}, err
	}
	containers, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return VolumeDetails{}, err
	}

	v := res.Volume
	d := VolumeDetails{
		Name:       v.Name,
		Driver:     v.Driver,
		Scope:      v.Scope,
		Mountpoint: oneLine(v.Mountpoint),
		Project:    v.Labels[labelProject],
		Created:    parseTime(v.CreatedAt),
		Options:    keyValues(v.Options),
		Labels:     userLabels(v.Labels),
	}
	for _, s := range containers.Items {
		for _, m := range s.Mounts {
			if m.Type == mount.TypeVolume && m.Name == name {
				d.Users = append(d.Users, VolumeUser{
					Container:   containerName(s.Names),
					Status:      s.Status,
					Destination: oneLine(m.Destination),
					ReadOnly:    !m.RW,
				})
			}
		}
	}
	slices.SortFunc(d.Users, func(a, b VolumeUser) int {
		return cmp.Or(cmp.Compare(a.Container, b.Container), cmp.Compare(a.Destination, b.Destination))
	})
	return d, nil
}

// ErrSizeUnknown oznacza, że sterownik wolumenu nie podaje rozmiaru.
var ErrSizeUnknown = errors.New("Docker nie zna rozmiaru tego wolumenu")

// VolumeSize liczy rozmiar wolumenu. Docker czyta przy tym z dysku wszystkie
// wolumeny, więc przy dużych może to potrwać.
func (c *Client) VolumeSize(ctx context.Context, name string) (int64, error) {
	res, err := c.api.DiskUsage(ctx, client.DiskUsageOptions{Volumes: true, Verbose: true})
	if err != nil {
		return 0, err
	}
	for _, v := range res.Volumes.Items {
		if v.Name == name && v.UsageData != nil && v.UsageData.Size >= 0 {
			return v.UsageData.Size, nil
		}
	}
	return 0, ErrSizeUnknown
}

// secretOption rozpoznaje hasła w opcjach montowania, np. przy udziałach CIFS.
var secretOption = regexp.MustCompile(`(?i)\b(pass(?:word|wd)?\d?=)[^,]*`)

func keyValues(m map[string]string) []string {
	var out []string
	for k, v := range m {
		out = append(out, secretOption.ReplaceAllString(oneLine(k+"="+v), "$1***"))
	}
	slices.Sort(out)
	return out
}
