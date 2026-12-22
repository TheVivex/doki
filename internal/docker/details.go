package docker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// Details to konfiguracja i stan kontenera. Zerowy limit oznacza brak limitu.
type Details struct {
	ID         string
	Name       string
	Service    string // usługa Compose, puste poza projektem
	Image      string
	Command    string
	User       string
	WorkingDir string

	Active       bool
	State        string
	Health       string // puste, gdy kontener nie ma healthchecka
	Created      time.Time
	Started      time.Time
	Finished     time.Time
	ExitCode     int
	OOMKilled    bool
	Error        string
	RestartCount int
	Restart      string // polityka restartu

	CPULimit          float64 // liczba rdzeni
	CPUSet            string
	CPUShares         int64
	MemoryLimit       int64
	MemoryReservation int64
	SwapLimit         int64 // -1: bez limitu, 0: nie ustawiono
	PidsLimit         int64

	NetworkMode string
	Networks    []Network
	Ports       string
	Mounts      []Mount
}

// Network to podłączenie kontenera do sieci.
type Network struct {
	Name    string
	IPs     []string // z długością prefiksu
	Gateway string
	MAC     string
	Aliases []string
}

// Mount to lokalizacja podpięta do kontenera.
type Mount struct {
	Type        string
	Name        string // nazwa wolumenu
	Source      string
	Destination string
	ReadOnly    bool
}

// Stats to chwilowe zużycie zasobów. Transfery liczone są od startu kontenera.
type Stats struct {
	CPUPercent  float64 // 100 oznacza jeden w pełni zajęty rdzeń
	CPUs        int     // rdzenie dostępne dla Dockera
	Memory      uint64
	MemoryLimit uint64 // bez limitu kontenera: pamięć hosta
	Pids        uint64
	NetRx       uint64
	NetTx       uint64
	DiskRead    uint64
	DiskWrite   uint64
}

// Describe zwraca konfigurację i stan kontenera.
func (c *Client) Describe(ctx context.Context, id string) (Details, error) {
	res, err := c.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return Details{}, err
	}
	info := res.Container
	if info.Config == nil || info.HostConfig == nil || info.State == nil {
		return Details{}, errors.New("niepełna odpowiedź Dockera")
	}
	cfg, host, state := info.Config, info.HostConfig, info.State

	d := Details{
		ID:         info.ID,
		Name:       strings.TrimPrefix(info.Name, "/"),
		Service:    cfg.Labels[labelService],
		Image:      cfg.Image,
		Command:    oneLine(strings.Join(append([]string{info.Path}, info.Args...), " ")),
		User:       cfg.User,
		WorkingDir: oneLine(cfg.WorkingDir),

		Active:       isActive(state.Status),
		State:        string(state.Status),
		Created:      parseTime(info.Created),
		Started:      parseTime(state.StartedAt),
		Finished:     parseTime(state.FinishedAt),
		ExitCode:     state.ExitCode,
		OOMKilled:    state.OOMKilled,
		Error:        oneLine(state.Error),
		RestartCount: info.RestartCount,
		Restart:      string(host.RestartPolicy.Name),

		CPULimit:          cpuLimit(host.Resources),
		CPUSet:            host.CpusetCpus,
		CPUShares:         host.CPUShares,
		MemoryLimit:       host.Memory,
		MemoryReservation: host.MemoryReservation,

		NetworkMode: string(host.NetworkMode),
		Mounts:      mounts(info.Mounts, host.Tmpfs),
	}
	if state.Health != nil && state.Health.Status != container.NoHealthcheck {
		d.Health = string(state.Health.Status)
	}
	if n := host.RestartPolicy.MaximumRetryCount; n > 0 {
		d.Restart += fmt.Sprintf(" (najwyżej %d)", n)
	}
	// API podaje sumę pamięci i swapu.
	switch {
	case host.MemorySwap < 0:
		d.SwapLimit = -1
	case host.MemorySwap > host.Memory && host.Memory > 0:
		d.SwapLimit = host.MemorySwap - host.Memory
	}
	if host.PidsLimit != nil && *host.PidsLimit > 0 {
		d.PidsLimit = *host.PidsLimit
	}

	ports := host.PortBindings // zatrzymany kontener ma tylko konfigurację
	if info.NetworkSettings != nil {
		d.Networks = networks(info.NetworkSettings.Networks)
		if len(info.NetworkSettings.Ports) > 0 {
			ports = info.NetworkSettings.Ports
		}
	}
	d.Ports = formatPorts(portSummaries(ports))
	return d, nil
}

// Stats mierzy bieżące zużycie zasobów. Docker potrzebuje na to ok. sekundy,
// bo użycie procesora wynika z różnicy dwóch próbek.
func (c *Client) Stats(ctx context.Context, id string) (Stats, error) {
	res, err := c.api.ContainerStats(ctx, id, client.ContainerStatsOptions{IncludePreviousSample: true})
	if err != nil {
		return Stats{}, err
	}
	defer res.Body.Close()
	var s container.StatsResponse
	if err := json.NewDecoder(res.Body).Decode(&s); err != nil {
		return Stats{}, fmt.Errorf("odczyt statystyk: %w", err)
	}

	out := Stats{
		CPUPercent:  cpuPercent(s),
		CPUs:        int(s.CPUStats.OnlineCPUs),
		Memory:      memoryUsage(s.MemoryStats),
		MemoryLimit: s.MemoryStats.Limit,
		Pids:        s.PidsStats.Current,
	}
	for _, n := range s.Networks {
		out.NetRx += n.RxBytes
		out.NetTx += n.TxBytes
	}
	for _, e := range s.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(e.Op) {
		case "read":
			out.DiskRead += e.Value
		case "write":
			out.DiskWrite += e.Value
		}
	}
	return out, nil
}

// cpuPercent liczy użycie tak samo jak docker stats.
func cpuPercent(s container.StatsResponse) float64 {
	used := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	system := float64(s.CPUStats.SystemUsage) - float64(s.PreCPUStats.SystemUsage)
	if used <= 0 || system <= 0 {
		return 0
	}
	return used / system * float64(s.CPUStats.OnlineCPUs) * 100
}

// memoryUsage odejmuje pamięć podręczną plików, którą jądro może w każdej
// chwili zwolnić; docker stats robi to samo.
func memoryUsage(m container.MemoryStats) uint64 {
	for _, k := range []string{"total_inactive_file", "inactive_file"} { // cgroup v1, v2
		if cache, ok := m.Stats[k]; ok && cache < m.Usage {
			return m.Usage - cache
		}
	}
	return m.Usage
}

func cpuLimit(r container.Resources) float64 {
	if r.NanoCPUs > 0 {
		return float64(r.NanoCPUs) / 1e9
	}
	if r.CPUQuota > 0 {
		period := r.CPUPeriod
		if period == 0 {
			period = 100_000 // domyślny okres CFS w mikrosekundach
		}
		return float64(r.CPUQuota) / float64(period)
	}
	return 0
}

func networks(in map[string]*network.EndpointSettings) []Network {
	var out []Network
	for _, name := range slices.Sorted(maps.Keys(in)) {
		n := Network{Name: name}
		if e := in[name]; e != nil {
			if e.IPAddress.IsValid() {
				n.IPs = append(n.IPs, netip.PrefixFrom(e.IPAddress, e.IPPrefixLen).String())
			}
			if e.GlobalIPv6Address.IsValid() {
				n.IPs = append(n.IPs, netip.PrefixFrom(e.GlobalIPv6Address, e.GlobalIPv6PrefixLen).String())
			}
			if e.Gateway.IsValid() {
				n.Gateway = e.Gateway.String()
			}
			n.MAC = e.MacAddress.String()
			n.Aliases = e.Aliases
		}
		out = append(out, n)
	}
	return out
}

func portSummaries(ports network.PortMap) []container.PortSummary {
	var out []container.PortSummary
	for port, bindings := range ports {
		p := container.PortSummary{PrivatePort: port.Num(), Type: string(port.Proto())}
		if len(bindings) == 0 {
			out = append(out, p)
		}
		for _, b := range bindings {
			p.IP = b.HostIP
			public, _ := strconv.ParseUint(b.HostPort, 10, 16) // puste: port losowy
			p.PublicPort = uint16(public)
			out = append(out, p)
		}
	}
	return out
}

func mounts(points []container.MountPoint, tmpfs map[string]string) []Mount {
	var out []Mount
	for _, p := range points {
		out = append(out, Mount{
			Type:        string(p.Type),
			Name:        p.Name,
			Source:      oneLine(p.Source),
			Destination: oneLine(p.Destination),
			ReadOnly:    !p.RW,
		})
	}
	// Montowania z --tmpfs nie trafiają na listę Mounts.
	for dst, opts := range tmpfs {
		out = append(out, Mount{
			Type:        "tmpfs",
			Destination: oneLine(dst),
			ReadOnly:    slices.Contains(strings.Split(opts, ","), "ro"),
		})
	}
	slices.SortFunc(out, func(a, b Mount) int { return cmp.Compare(a.Destination, b.Destination) })
	return out
}

// parseTime zwraca czas zerowy, gdy zdarzenie jeszcze nie nastąpiło.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// oneLine przygotowuje dowolny tekst do pokazania w jednej linii.
func oneLine(s string) string {
	return cleanLine(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
}
