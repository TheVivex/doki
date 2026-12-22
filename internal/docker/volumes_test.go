package docker

import (
	"reflect"
	"testing"
	"time"
)

func TestVolumes(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/volumes": `{"Volumes":[
			{"Name":"wolny","CreatedAt":"2026-12-22T11:00:00Z"},
			{"Name":"dane","CreatedAt":"2026-12-22T11:00:00Z","Labels":{"com.docker.compose.project":"sklep"}}]}`,
		"/containers/json": `[
			{"Id":"1","Names":["/web"],"Mounts":[{"Type":"volume","Name":"dane","Destination":"/a"},{"Type":"volume","Name":"dane","Destination":"/b"}]},
			{"Id":"2","Names":["/db"],"Mounts":[{"Type":"volume","Name":"dane"},{"Type":"bind","Name":"","Source":"/srv"}]}]`,
	})
	got, err := c.Volumes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	want := []Volume{
		{Name: "dane", Project: "sklep", Created: created, UsedBy: []string{"db", "web"}},
		{Name: "wolny", Created: created},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}
