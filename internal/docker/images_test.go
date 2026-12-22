package docker

import (
	"slices"
	"testing"
	"time"
)

func TestImages(t *testing.T) {
	c := newTestClient(t, map[string]string{"/images/json": `[
		{"Id":"sha256:a1","RepoTags":[],"RepoDigests":[],"Size":1,"Created":100},
		{"Id":"sha256:b1","RepoTags":["web:2","localhost:5000/web:1"],"Size":2,"Created":200},
		{"Id":"sha256:c1","RepoTags":null,"RepoDigests":["app@sha256:ff"],"Size":3,"Created":0}
	]`, "/containers/json": `[
		{"Id":"1","ImageID":"sha256:b1","State":"running"},
		{"Id":"2","ImageID":"sha256:b1","State":"exited"}
	]`})
	got, err := c.Images(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []Image{
		{ID: "c1", Repository: "app", Tag: "<none>", Size: 3},
		{ID: "b1", Repository: "localhost:5000/web", Tag: "1", Size: 2, Containers: 2, Created: time.Unix(200, 0)},
		{ID: "b1", Repository: "web", Tag: "2", Size: 2, Containers: 2, Created: time.Unix(200, 0)},
		{ID: "a1", Repository: "<none>", Tag: "<none>", Size: 1, Created: time.Unix(100, 0)},
	}
	if !slices.Equal(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}

func TestImageRef(t *testing.T) {
	for want, img := range map[string]Image{
		"localhost:5000/web:1": {ID: "b1", Repository: "localhost:5000/web", Tag: "1"},
		"sha256:c1":            {ID: "c1", Repository: "app", Tag: "<none>"},
		"sha256:a1":            {ID: "a1", Repository: "<none>", Tag: "<none>"},
	} {
		if got := img.Ref(); got != want {
			t.Errorf("%q, oczekiwano %q", got, want)
		}
	}
}
