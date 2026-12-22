package docker

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestDescribeVolume(t *testing.T) {
	c := newTestClient(t, map[string]string{
		"/volumes/dane": `{"Name":"dane","Driver":"local","Scope":"local","Mountpoint":"/var/lib/dane","CreatedAt":"2026-12-22T11:00:00Z",
			"Options":{"type":"cifs","o":"username=ala,password=tajne,rw"},
			"Labels":{"com.docker.compose.project":"sklep","com.docker.compose.volume":"dane","rola":"baza"}}`,
		"/containers/json": `[
			{"Id":"1","Names":["/web"],"Status":"Up 1 hour","Mounts":[{"Type":"volume","Name":"dane","Destination":"/b"},{"Type":"volume","Name":"inny","Destination":"/c"}]},
			{"Id":"2","Names":["/db"],"Status":"Exited (0)","Mounts":[{"Type":"volume","Name":"dane","Destination":"/a","RW":true}]}]`,
	})
	got, err := c.DescribeVolume(t.Context(), "dane")
	if err != nil {
		t.Fatal(err)
	}
	want := VolumeDetails{
		Name: "dane", Driver: "local", Scope: "local", Mountpoint: "/var/lib/dane", Project: "sklep",
		Created: time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC),
		Options: []string{"o=username=ala,password=***,rw", "type=cifs"},
		Labels:  []string{"rola=baza"},
		Users: []VolumeUser{
			{Container: "db", Status: "Exited (0)", Destination: "/a"},
			{Container: "web", Status: "Up 1 hour", Destination: "/b", ReadOnly: true},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}

func TestVolumeSize(t *testing.T) {
	c := newTestClient(t, map[string]string{"/system/df": `{"Volumes":[
		{"Name":"dane","UsageData":{"Size":47965405,"RefCount":1}},{"Name":"zdalny","UsageData":{"Size":-1,"RefCount":1}}]}`})
	if got, err := c.VolumeSize(t.Context(), "dane"); err != nil || got != 47965405 {
		t.Errorf("rozmiar %d, błąd %v", got, err)
	}
	if _, err := c.VolumeSize(t.Context(), "zdalny"); !errors.Is(err, ErrSizeUnknown) {
		t.Errorf("nieznany rozmiar: %v", err)
	}
}
