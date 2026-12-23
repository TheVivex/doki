package docker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
)

// logFollower śledzi logi jednego kontenera projektu.
type logFollower struct {
	id      string
	name    string
	last    time.Time // czas ostatniej wysłanej linii
	running bool
	again   bool // kontener wystartował, zanim skończył się poprzedni strumień
}

// FollowProjectLogs wysyła do lines ostatnie tail linii logów każdego kontenera
// projektu, ułożone według czasu, a potem nowe na bieżąco. Obejmuje też kontenery
// uruchomione później, więc kończy się dopiero po błędzie lub anulowaniu ctx.
func (c *Client) FollowProjectLogs(ctx context.Context, project string, tail int, lines chan<- LogLine) error {
	var wg sync.WaitGroup
	defer wg.Wait() // po powrocie nikt nie może już pisać do lines
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	label := labelProject + "=" + project
	// Zdarzenia przed listą, żeby nie przegapić kontenera uruchomionego pomiędzy.
	started := c.api.Events(ctx, client.EventsListOptions{
		Filters: make(client.Filters).Add("type", string(events.ContainerEventType)).
			Add("event", string(events.ActionStart)).Add("label", label),
	})
	res, err := c.api.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", label),
	})
	if err != nil {
		return err
	}

	followers := map[string]*logFollower{}
	ids := make([]string, 0, len(res.Items))
	for _, s := range res.Items {
		followers[s.ID] = &logFollower{id: s.ID, name: shortName(containerName(s.Names), project)}
		ids = append(ids, s.ID)
	}
	if err := c.projectLogHistory(ctx, followers, ids, tail, lines); err != nil {
		return err
	}

	finished := make(chan *logFollower)
	follow := func(f *logFollower) {
		f.running, f.again = true, false
		wg.Go(func() {
			c.followFrom(ctx, f, lines)
			select {
			case finished <- f:
			case <-ctx.Done():
			}
		})
	}
	for _, f := range followers {
		follow(f)
	}
	for {
		select {
		case e := <-started.Messages:
			f := followers[e.Actor.ID]
			if f == nil {
				f = &logFollower{id: e.Actor.ID, name: shortName(e.Actor.Attributes["name"], project)}
				followers[f.id] = f
			}
			if f.running {
				f.again = true
			} else {
				follow(f)
			}
		case f := <-finished:
			f.running = false
			if f.again {
				follow(f)
			}
		case err := <-started.Err:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("zdarzenia Dockera: %w", err)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// projectLogHistory wysyła dotychczasowe logi wszystkich kontenerów według czasu.
// Kontenery, których logów nie da się czytać, usuwa z followers.
func (c *Client) projectLogHistory(ctx context.Context, followers map[string]*logFollower, ids []string, tail int, lines chan<- LogLine) error {
	type result struct {
		lines []LogLine
		err   error
	}
	// Błąd jednego kontenera, np. sterownika logów bez odczytu, nie może zasłonić pozostałych.
	byID, _ := forEach(ctx, ids, func(ctx context.Context, id string) (result, error) {
		got, err := c.pastLogs(ctx, id, tail)
		return result{got, err}, nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var all []LogLine
	for _, id := range ids {
		f, r := followers[id], byID[id]
		for _, line := range r.lines {
			line.Container = f.name
			all = append(all, line)
			if line.Time.After(f.last) {
				f.last = line.Time
			}
		}
		if r.err != nil {
			delete(followers, id)
			if !isGone(r.err) {
				all = append(all, logFailure(f.name, r.err))
			}
		}
	}
	slices.SortStableFunc(all, func(a, b LogLine) int { return a.Time.Compare(b.Time) })
	for _, line := range all {
		if err := sendLine(ctx, lines, line); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) pastLogs(ctx context.Context, id string, tail int) ([]LogLine, error) {
	var out []LogLine
	err := c.eachLog(ctx, id, logOptions(tail, false), func(line LogLine) { out = append(out, line) })
	return out, err
}

// followFrom wysyła logi nowsze niż f.last, aż kontener się zatrzyma.
func (c *Client) followFrom(ctx context.Context, f *logFollower, lines chan<- LogLine) {
	options := logOptions(-1, true)
	if !f.last.IsZero() {
		options.Since = f.last.Add(time.Nanosecond).Format(time.RFC3339Nano)
	}
	err := c.eachLog(ctx, f.id, options, func(line LogLine) {
		if line.Time.After(f.last) {
			f.last = line.Time
		}
		line.Container = f.name
		_ = sendLine(ctx, lines, line)
	})
	if err != nil && ctx.Err() == nil && !isGone(err) {
		_ = sendLine(ctx, lines, logFailure(f.name, err))
	}
}

// eachLog wywołuje do dla każdej linii, zawsze z tej samej gorutyny.
func (c *Client) eachLog(ctx context.Context, id string, options client.ContainerLogsOptions, do func(LogLine)) error {
	lines := make(chan LogLine)
	var err error
	go func() {
		defer close(lines)
		err = c.readLogs(ctx, id, options, lines)
	}()
	for line := range lines {
		do(line)
	}
	return err
}

func sendLine(ctx context.Context, lines chan<- LogLine, line LogLine) error {
	select {
	case lines <- line:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func logFailure(name string, err error) LogLine {
	return LogLine{Time: time.Now(), Container: name, Text: "Nie udało się pobrać logów: " + oneLine(err.Error())}
}

// isGone: kontener już usunięto albo właśnie jest usuwany.
func isGone(err error) bool { return errdefs.IsNotFound(err) || errdefs.IsConflict(err) }

// shortName pomija nazwę projektu, którą compose poprzedza nazwy kontenerów.
func shortName(name, project string) string {
	short := strings.TrimPrefix(name, project+"-")
	return cmp.Or(short, name)
}
