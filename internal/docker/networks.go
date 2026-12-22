package docker

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// NetworkInfo to sieć na liście sieci.
type NetworkInfo struct {
	ID      string
	Name    string
	Driver  string
	Subnets []string
	Builtin bool     // sieć Dockera, której nie można usunąć
	UsedBy  []string // nazwy kontenerów, razem z zatrzymanymi
}

// NetworkDetails to konfiguracja sieci i podłączone do niej kontenery.
type NetworkDetails struct {
	NetworkInfo
	Scope    string
	Project  string
	Created  time.Time
	Internal bool // bez dostępu na zewnątrz
	IPv6     bool
	Gateways []string
	Options  []string // „klucz=wartość”
	Labels   []string // „klucz=wartość”, bez etykiet Compose
	Users    []NetworkUser
}

// NetworkUser to kontener podłączony do sieci.
type NetworkUser struct {
	Container string
	Status    string
	Endpoint  Network // zatrzymany kontener nie ma adresów
}

// Networks zwraca sieci posortowane po nazwie.
func (c *Client) Networks(ctx context.Context) ([]NetworkInfo, error) {
	res, err := c.api.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, err
	}
	containers, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, err
	}
	out := make([]NetworkInfo, 0, len(res.Items))
	for _, n := range res.Items {
		out = append(out, networkInfo(n.Network, networkUsers(n.Network, containers.Items)))
	}
	slices.SortFunc(out, func(a, b NetworkInfo) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// DescribeNetwork zwraca szczegóły sieci o podanym ID.
func (c *Client) DescribeNetwork(ctx context.Context, id string) (NetworkDetails, error) {
	res, err := c.api.NetworkInspect(ctx, id, client.NetworkInspectOptions{})
	if err != nil {
		return NetworkDetails{}, err
	}
	containers, err := c.api.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return NetworkDetails{}, err
	}
	n := res.Network.Network
	users := networkUsers(n, containers.Items)
	d := NetworkDetails{
		NetworkInfo: networkInfo(n, users),
		Scope:       n.Scope,
		Project:     n.Labels[labelProject],
		Created:     n.Created,
		Internal:    n.Internal,
		IPv6:        n.EnableIPv6,
		Options:     keyValues(n.Options),
		Labels:      userLabels(n.Labels),
		Users:       users,
	}
	for _, cfg := range n.IPAM.Config {
		if cfg.Gateway.IsValid() {
			d.Gateways = append(d.Gateways, cfg.Gateway.String())
		}
	}
	return d, nil
}

// NewNetwork opisuje sieć do utworzenia. Pusta podsieć oznacza wybór Dockera.
type NewNetwork struct {
	Name     string
	Subnet   netip.Prefix
	Internal bool // bez dostępu na zewnątrz
}

// CreateNetwork tworzy sieć typu bridge i zwraca jej ID.
func (c *Client) CreateNetwork(ctx context.Context, n NewNetwork) (string, error) {
	opts := client.NetworkCreateOptions{Driver: "bridge", Internal: n.Internal}
	if n.Subnet.IsValid() {
		opts.IPAM = &network.IPAM{Config: []network.IPAMConfig{{Subnet: n.Subnet}}}
		if n.Subnet.Addr().Is6() {
			ipv6 := true
			opts.EnableIPv6 = &ipv6
		}
	}
	res, err := c.api.NetworkCreate(ctx, n.Name, opts)
	return res.ID, err
}

// RemoveNetwork usuwa sieć o podanym ID.
func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	_, err := c.api.NetworkRemove(ctx, id, client.NetworkRemoveOptions{})
	return err
}

func networkInfo(n network.Network, users []NetworkUser) NetworkInfo {
	info := NetworkInfo{
		ID:      n.ID,
		Name:    n.Name,
		Driver:  n.Driver,
		Builtin: slices.Contains([]string{"bridge", "host", "none"}, n.Name),
	}
	for _, cfg := range n.IPAM.Config {
		if cfg.Subnet != (netip.Prefix{}) {
			info.Subnets = append(info.Subnets, cfg.Subnet.String())
		}
	}
	for _, u := range users {
		info.UsedBy = append(info.UsedBy, u.Container)
	}
	return info
}

// networkUsers wybiera kontenery podłączone do sieci, posortowane po nazwie.
func networkUsers(n network.Network, containers []container.Summary) []NetworkUser {
	var out []NetworkUser
	for _, s := range containers {
		if s.NetworkSettings == nil {
			continue
		}
		for _, endpoint := range networks(s.NetworkSettings.Networks) {
			// Kontener, który jeszcze nie wystartował, zna tylko nazwę sieci.
			id := ""
			if e := s.NetworkSettings.Networks[endpoint.Name]; e != nil {
				id = e.NetworkID
			}
			if id == n.ID || id == "" && endpoint.Name == n.Name {
				out = append(out, NetworkUser{Container: containerName(s.Names), Status: s.Status, Endpoint: endpoint})
			}
		}
	}
	slices.SortFunc(out, func(a, b NetworkUser) int { return cmp.Compare(a.Container, b.Container) })
	return out
}

// userLabels pomija etykiety, które dodaje sam Compose.
func userLabels(labels map[string]string) []string {
	return slices.DeleteFunc(keyValues(labels), func(l string) bool {
		return strings.HasPrefix(l, "com.docker.compose.")
	})
}
