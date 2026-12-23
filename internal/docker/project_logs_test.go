package docker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFollowProjectLogs(t *testing.T) {
	const t3 = "2026-12-22T11:11:13.300000000Z"
	restart := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.50")
		w.Header().Set("Content-Type", "application/json")
		follow, since := r.URL.Query().Get("follow") == "1", r.URL.Query().Get("since")
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "/events"):
			w.(http.Flusher).Flush()
			select {
			case <-restart:
			case <-r.Context().Done():
				return
			}
			fmt.Fprintln(w, `{"Type":"container","Action":"start","Actor":{"ID":"new","Attributes":{"name":"sklep-new-1"}}}`)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case strings.HasSuffix(path, "/containers/json"):
			fmt.Fprint(w, `[{"Id":"web","Names":["/sklep-web-1"]},{"Id":"db","Names":["/baza"]},{"Id":"mute","Names":["/sklep-mute-1"]}]`)
		case strings.HasSuffix(path, "/json"):
			fmt.Fprint(w, `{"Config":{}}`)
		case strings.HasSuffix(path, "/web/logs") && !follow:
			fmt.Fprint(w, frame(1, t2+" drugi\n"))
		case strings.HasSuffix(path, "/web/logs"):
			if !strings.HasSuffix(since, ".200000001") {
				t.Errorf("since = %q", since)
			}
			fmt.Fprint(w, frame(1, t3+" trzeci\n"))
		case strings.HasSuffix(path, "/db/logs") && !follow:
			fmt.Fprint(w, frame(1, t1+" pierwszy\n"))
		case strings.HasSuffix(path, "/mute/logs"):
			w.WriteHeader(http.StatusNotImplemented)
			fmt.Fprint(w, `{"message":"brak odczytu"}`)
		case strings.HasSuffix(path, "/new/logs"):
			fmt.Fprint(w, frame(1, t3+" nowy\n"))
		}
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
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	lines, done := make(chan LogLine), make(chan error, 1)
	go func() { done <- c.FollowProjectLogs(ctx, "sklep", 10, lines) }()

	for i, want := range []string{"baza: pierwszy", "web-1: drugi", "mute-1: Nie udało się pobrać logów", "web-1: trzeci", "new-1: nowy"} {
		if i == 4 {
			close(restart)
		}
		select {
		case l := <-lines:
			if got := l.Container + ": " + l.Text; !strings.HasPrefix(got, want) {
				t.Errorf("linia %d: %q, oczekiwano %q", i, got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("brak linii %q", want)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("błąd %v", err)
	}
}
