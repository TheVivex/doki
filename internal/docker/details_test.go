package docker

import (
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newTestClient(t *testing.T, responses map[string]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.50")
		w.Header().Set("Content-Type", "application/json")
		for suffix, body := range responses {
			if strings.HasSuffix(r.URL.Path, suffix) {
				w.Write([]byte(body))
			}
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("DOCKER_HOST", "tcp://"+srv.Listener.Addr().String())
	t.Setenv("DOCKER_TLS_VERIFY", "")
	t.Setenv("DOCKER_CERT_PATH", "")
	t.Setenv("DOCKER_API_VERSION", "")
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestDescribe(t *testing.T) {
	c := newTestClient(t, map[string]string{"/containers/x/json": `{
		"Id":"x","Name":"/web","Path":"sh","Args":["-c","a\nb"],"RestartCount":2,
		"Created":"2026-12-22T11:00:00Z",
		"State":{"Status":"running","StartedAt":"2026-12-22T11:00:01Z","FinishedAt":"0001-01-01T00:00:00Z","Health":{"Status":"healthy"}},
		"Config":{"Image":"nginx","User":"app","WorkingDir":"/srv"},
		"HostConfig":{"NetworkMode":"siec","RestartPolicy":{"Name":"on-failure","MaximumRetryCount":3},
			"CpuQuota":150000,"Memory":1000,"MemorySwap":1500,"PidsLimit":50,"Tmpfs":{"/tmp":"ro,size=1m"}},
		"NetworkSettings":{"Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}],"443/tcp":null},
			"Networks":{"siec":{"IPAddress":"172.18.0.2","IPPrefixLen":16,"Gateway":"172.18.0.1","MacAddress":"02:42:ac:12:00:02","Aliases":["www"],"GlobalIPv6Address":""}}},
		"Mounts":[{"Type":"volume","Name":"dane","Source":"/var/lib/docker/volumes/dane/_data","Destination":"/data","RW":true}]
	}`})
	got, err := c.Describe(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}
	want := Details{
		ID: "x", Name: "web", Image: "nginx", Command: "sh -c a b", User: "app", WorkingDir: "/srv",
		Active: true, State: "running", Health: "healthy",
		Created:      time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC),
		Started:      time.Date(2026, 12, 22, 11, 0, 1, 0, time.UTC),
		RestartCount: 2, Restart: "on-failure (najwyżej 3)",
		CPULimit: 1.5, MemoryLimit: 1000, SwapLimit: 500, PidsLimit: 50,
		NetworkMode: "siec",
		Networks: []Network{{Name: "siec", IPs: []string{"172.18.0.2/16"}, Gateway: "172.18.0.1",
			MAC: "02:42:ac:12:00:02", Aliases: []string{"www"}}},
		Ports: "8080→80/tcp, 443/tcp",
		Mounts: []Mount{
			{Type: "volume", Name: "dane", Source: "/var/lib/docker/volumes/dane/_data", Destination: "/data"},
			{Type: "tmpfs", Destination: "/tmp", ReadOnly: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}

func TestStats(t *testing.T) {
	c := newTestClient(t, map[string]string{"/containers/x/stats": `{
		"cpu_stats":{"cpu_usage":{"total_usage":300},"system_cpu_usage":2000,"online_cpus":4},
		"precpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":1000},
		"memory_stats":{"usage":1000,"limit":4000,"stats":{"inactive_file":300}},
		"pids_stats":{"current":6},
		"networks":{"eth0":{"rx_bytes":1,"tx_bytes":2},"eth1":{"rx_bytes":10,"tx_bytes":20}},
		"blkio_stats":{"io_service_bytes_recursive":[{"op":"read","value":5},{"op":"Write","value":7},{"op":"read","value":1}]}
	}`})
	got, err := c.Stats(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.CPUPercent-80) > 1e-9 {
		t.Errorf("procesor %v%%, oczekiwano 80%%", got.CPUPercent)
	}
	got.CPUPercent = 0
	want := Stats{CPUs: 4, Memory: 700, MemoryLimit: 4000, Pids: 6, NetRx: 11, NetTx: 22, DiskRead: 6, DiskWrite: 7}
	if got != want {
		t.Errorf("otrzymano %+v, oczekiwano %+v", got, want)
	}
}
