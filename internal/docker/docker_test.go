package docker

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestContainers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.50")
		if !strings.HasSuffix(r.URL.Path, "/containers/json") {
			return
		}
		if r.URL.Query().Get("all") != "1" {
			t.Error("zapytanie pomija zatrzymane kontenery")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[
			{"Id":"c1","Names":["/app"],"Image":"app","Status":"Exited (0) 1 hour ago","State":"exited"},
			{"Id":"b1","Names":["/web"],"Image":"nginx","Status":"Up 2 hours","State":"running","Labels":{"com.docker.compose.project":"sklep"},"Ports":[
				{"PrivatePort":443,"Type":"tcp"},
				{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},
				{"IP":"::","PrivatePort":80,"PublicPort":8080,"Type":"tcp"}]},
			{"Id":"a1","Names":["/web/baza","/db"],"Image":"postgres","Status":"Up 1 hour (Paused)","State":"paused","Ports":[
				{"IP":"127.0.0.1","PrivatePort":5432,"PublicPort":5432,"Type":"tcp"}]}
		]`))
	}))
	defer srv.Close()
	t.Setenv("DOCKER_HOST", "tcp://"+srv.Listener.Addr().String())
	t.Setenv("DOCKER_TLS_VERIFY", "")
	t.Setenv("DOCKER_CERT_PATH", "")
	t.Setenv("DOCKER_API_VERSION", "")

	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got, err := c.Containers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []Container{
		{ID: "a1", Name: "db", Image: "postgres", Status: "Up 1 hour (Paused)", Ports: "127.0.0.1:5432→5432/tcp", Active: true},
		{ID: "b1", Name: "web", Image: "nginx", Status: "Up 2 hours", Ports: "8080→80/tcp, 443/tcp", Active: true, Project: "sklep"},
		{ID: "c1", Name: "app", Image: "app", Status: "Exited (0) 1 hour ago"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("otrzymano %+v\noczekiwano %+v", got, want)
	}
}
