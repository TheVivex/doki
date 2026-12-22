package docker

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/containerd/errdefs"
)

func TestDescribeProject(t *testing.T) {
	inspect := `{"Id":%q,"Name":"/%s","State":{"Status":"running"},"HostConfig":{},"Config":{"Labels":{"com.docker.compose.service":%q}}}`
	c := newTestClient(t, map[string]string{
		"/containers/json":   `[{"Id":"1"},{"Id":"2"},{"Id":"3"}]`,
		"/containers/1/json": fmt.Sprintf(inspect, "1", "p-web-2", "web"),
		"/containers/2/json": fmt.Sprintf(inspect, "2", "p-web-1", "web"),
		"/containers/3/json": fmt.Sprintf(inspect, "3", "p-db-1", "db"),
	})
	got, err := c.DescribeProject(t.Context(), "p")
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, d := range got {
		order = append(order, d.Service+"/"+d.Name)
	}
	if fmt.Sprint(order) != "[db/p-db-1 web/p-web-1 web/p-web-2]" {
		t.Errorf("kolejność %v", order)
	}
}

func TestForEachErrors(t *testing.T) {
	failure := errors.New("awaria")
	get := func(_ context.Context, id string) (int, error) {
		switch id {
		case "zniknął":
			return 0, fmt.Errorf("brak: %w", errdefs.ErrNotFound)
		case "zły":
			return 0, failure
		}
		return len(id), nil
	}
	got, err := forEach(t.Context(), []string{"abc", "zniknął"}, get)
	if err != nil || len(got) != 1 || got["abc"] != 3 {
		t.Errorf("wynik %v, błąd %v", got, err)
	}
	if _, err := forEach(t.Context(), []string{"abc", "zły"}, get); !errors.Is(err, failure) {
		t.Errorf("błąd %v", err)
	}
}
