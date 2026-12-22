package docker

import (
	"net/netip"
	"reflect"
	"testing"
	"time"
)

func TestCreateNetwork(t *testing.T) {
	c := newTestClient(t, map[string]string{"/networks/create": `{"Id":"nowa"}`})
	id, err := c.CreateNetwork(t.Context(), NewNetwork{Name: "siec", Subnet: netip.MustParsePrefix("10.5.0.0/24")})
	if err != nil || id != "nowa" {
		t.Errorf("ID %q, błąd %v", id, err)
	}
}

func TestNetworks(t *testing.T) {
	siec := `{"Id":"n1","Name":"siec","Driver":"bridge","Scope":"local","Created":"2026-12-22T11:00:00Z","Internal":true,
		"IPAM":{"Config":[{"Subnet":"172.20.0.0/16","Gateway":"172.20.0.1"}]},
		"Labels":{"com.docker.compose.project":"sklep","rola":"tyl"},"Options":{"mtu":"1400"}}`
	c := newTestClient(t, map[string]string{
		"/networks":    `[` + siec + `,{"Id":"n0","Name":"host","Driver":"host","IPAM":{"Config":null}}]`,
		"/networks/n1": siec,
		"/containers/json": `[
			{"Id":"1","Names":["/web"],"Status":"Up","NetworkSettings":{"Networks":{"siec":{"NetworkID":"n1","IPAddress":"172.20.0.2","IPPrefixLen":16,"MacAddress":"02:42:ac:14:00:02"}}}},
			{"Id":"2","Names":["/nowy"],"Status":"Created","NetworkSettings":{"Networks":{"siec":{"NetworkID":"","IPAddress":""}}}},
			{"Id":"3","Names":["/obcy"],"Status":"Up","NetworkSettings":{"Networks":{"siec":{"NetworkID":"inna-o-tej-nazwie"}}}}]`,
	})
	info := NetworkInfo{ID: "n1", Name: "siec", Driver: "bridge", Subnets: []string{"172.20.0.0/16"}, UsedBy: []string{"nowy", "web"}}

	list, err := c.Networks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []NetworkInfo{{ID: "n0", Name: "host", Driver: "host", Builtin: true}, info}; !reflect.DeepEqual(list, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", list, want)
	}

	got, err := c.DescribeNetwork(t.Context(), "n1")
	if err != nil {
		t.Fatal(err)
	}
	want := NetworkDetails{
		NetworkInfo: info, Scope: "local", Project: "sklep", Internal: true,
		Created:  time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC),
		Gateways: []string{"172.20.0.1"}, Options: []string{"mtu=1400"}, Labels: []string{"rola=tyl"},
		Users: []NetworkUser{
			{Container: "nowy", Status: "Created", Endpoint: Network{Name: "siec"}},
			{Container: "web", Status: "Up", Endpoint: Network{Name: "siec", IPs: []string{"172.20.0.2/16"}, MAC: "02:42:ac:14:00:02"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("otrzymano  %+v\noczekiwano %+v", got, want)
	}
}
