package docker

import (
	"reflect"
	"testing"
)

func TestUsage(t *testing.T) {
	// Połowa czasu maszyny z 4 rdzeniami, czyli 2 rdzenie.
	stats := `{"memory_stats":{"usage":1024,"limit":4096},
		"cpu_stats":{"cpu_usage":{"total_usage":150},"system_cpu_usage":300,"online_cpus":4},
		"precpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":200}}`
	c := newTestClient(t, map[string]string{
		"/containers/wolny/json":  `{"Id":"wolny","HostConfig":{}}`,
		"/containers/wolny/stats": stats,
		"/containers/limit/json":  `{"Id":"limit","HostConfig":{"NanoCpus":2000000000}}`,
		"/containers/limit/stats": stats,
		"/containers/zly/json":    `{"Id":"zly","HostConfig":{}}`,
		"/containers/zly/stats":   `to nie json`,
		"/containers/pusty/json":  `{"Id":"pusty","HostConfig":{}}`,
		"/containers/pusty/stats": `{}`,
	})
	got := c.Usage(t.Context(), []string{"wolny", "limit", "zly", "pusty"})
	want := map[string]Usage{"wolny": {CPU: 0.5, Memory: 0.25}, "limit": {CPU: 1, Memory: 0.25}, "pusty": {}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano %+v, oczekiwano %+v", got, want)
	}
}
