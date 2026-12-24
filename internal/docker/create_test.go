package docker

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestCreateContainer(t *testing.T) {
	for _, tt := range []struct {
		name       string
		startError bool
		want       []string
	}{
		{"działa", false, []string{"POST /containers/create", "POST /containers/nowy/start"}},
		{"nie startuje", true, []string{"POST /containers/create", "POST /containers/nowy/start", "DELETE /containers/nowy"}},
	} {
		var calls []string
		var body struct {
			Image      string
			Env        []string
			HostConfig struct{ NetworkMode string }
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Api-Version", "1.50")
			w.Header().Set("Content-Type", "application/json")
			i := strings.Index(r.URL.Path, "/containers/")
			if i < 0 {
				return // ustalanie wersji API
			}
			calls = append(calls, r.Method+" "+r.URL.Path[i:])
			switch {
			case strings.HasSuffix(r.URL.Path, "/create"):
				if name := r.URL.Query().Get("name"); name != "web" {
					t.Errorf("nazwa %q", name)
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				w.WriteHeader(http.StatusCreated)
				io.WriteString(w, `{"Id":"nowy"}`)
			case strings.HasSuffix(r.URL.Path, "/start") && tt.startError:
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `{"message":"powód"}`)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		}))
		t.Setenv("DOCKER_HOST", "tcp://"+srv.Listener.Addr().String())
		t.Setenv("DOCKER_TLS_VERIFY", "")
		t.Setenv("DOCKER_CERT_PATH", "")
		t.Setenv("DOCKER_API_VERSION", "")
		c, err := New()
		if err != nil {
			t.Fatal(err)
		}
		id, err := c.CreateContainer(t.Context(), NewContainer{Image: "nginx:1", Name: "web", Env: []string{"A=1"}, Network: "siec"})
		c.Close()
		srv.Close()

		if tt.startError {
			if err == nil || !strings.Contains(err.Error(), "powód") {
				t.Errorf("%s: błąd %v", tt.name, err)
			}
		} else if err != nil || id != "nowy" {
			t.Errorf("%s: ID %q, błąd %v", tt.name, id, err)
		}
		if !slices.Equal(calls, tt.want) {
			t.Errorf("%s: zapytania %v", tt.name, calls)
		}
		if body.Image != "nginx:1" || !slices.Equal(body.Env, []string{"A=1"}) || body.HostConfig.NetworkMode != "siec" {
			t.Errorf("%s: treść %+v", tt.name, body)
		}
	}
}
