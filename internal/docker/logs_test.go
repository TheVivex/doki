package docker

import (
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func frame(stream byte, s string) string {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return string(h) + s
}

const (
	t1 = "2026-12-22T11:11:11.100000000Z"
	t2 = "2026-12-22T11:11:12.200000000Z"
)

func line(ts, text string) LogLine {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		panic(err)
	}
	return LogLine{Time: t, Text: text}
}

func TestFollowLogs(t *testing.T) {
	tests := []struct {
		name string
		tty  bool
		body string
		want []LogLine
	}{
		{
			name: "stdout i stderr",
			body: frame(1, t1+" począ") + frame(2, t2+" błąd\n") + frame(1, t2+" tek\n") +
				frame(1, t2+" \n") + frame(1, t2+" bez końca"),
			want: []LogLine{line(t2, "błąd"), line(t1, "początek"), line(t2, ""), line(t2, "bez końca")},
		},
		{
			name: "tty",
			tty:  true,
			body: t1 + " \x1b[31mczerwony\x1b[0m\r\n" + t2 + " 10%\r100%\r\n" + t2 + " a\tb\x07\n",
			want: []LogLine{line(t1, "czerwony"), line(t2, "100%"), line(t2, "a    b")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Api-Version", "1.50")
				switch {
				case strings.HasSuffix(r.URL.Path, "/containers/x/json"):
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"Id":"x","Config":{"Tty":%t}}`, tt.tty)
				case strings.HasSuffix(r.URL.Path, "/containers/x/logs"):
					if q := r.URL.Query(); q.Get("tail") != "10" || q.Get("follow") != "1" || q.Get("timestamps") != "1" {
						t.Errorf("nieoczekiwane parametry: %v", q)
					}
					w.Write([]byte(tt.body))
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
			lines := make(chan LogLine, 100)
			if err := c.FollowLogs(t.Context(), "x", 10, lines); err != nil {
				t.Fatal(err)
			}
			close(lines)
			if got := slices.Collect(func(yield func(LogLine) bool) {
				for l := range lines {
					if !yield(l) {
						return
					}
				}
			}); !slices.Equal(got, tt.want) {
				t.Errorf("otrzymano %v, oczekiwano %v", got, tt.want)
			}
		})
	}
}

func TestLineWriterSplitsHugeLine(t *testing.T) {
	lines := make(chan LogLine, 10)
	w := &lineWriter{ctx: t.Context(), lines: lines}
	if _, err := w.Write([]byte(strings.Repeat("a", maxLineBytes+5) + "\n")); err != nil {
		t.Fatal(err)
	}
	if a, b := len((<-lines).Text), len((<-lines).Text); a != maxLineBytes || b != 5 {
		t.Errorf("długości %d i %d", a, b)
	}
}
