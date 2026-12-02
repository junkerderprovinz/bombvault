package dockercli

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// serveNetwork answers the network calls: the list, an inspect by name and a
// create, which Docker from API 1.44 on refuses for a name it has.
func (e *engine) serveNetwork(w http.ResponseWriter, r *http.Request, path string) {
	switch {
	case r.Method == http.MethodGet && path == "/networks":
		list := []network.Summary{}
		for _, n := range e.networks {
			list = append(list, network.Summary{Network: n.Network})
		}
		_ = json.NewEncoder(w).Encode(list)
	case r.Method == http.MethodPost && path == "/networks/create":
		var req network.CreateRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Name == e.createdElsewhere {
			e.networks = append(e.networks, &network.Inspect{Network: network.Network{Name: req.Name, Driver: "bridge"}})
		}
		switch {
		case e.netRefusal != "":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": e.netRefusal})
			return
		case e.network(req.Name) != nil && !e.duplicates:
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"message":"network with name ` + req.Name + ` already exists"}`))
			return
		}
		n := &network.Inspect{Network: network.Network{
			Name: req.Name, ID: strings.Repeat("9", 64), Driver: req.Driver, Internal: req.Internal,
			Attachable: req.Attachable, Options: req.Options, Labels: req.Labels,
		}}
		if req.EnableIPv6 != nil {
			n.EnableIPv6 = *req.EnableIPv6
		}
		if req.IPAM != nil {
			n.IPAM = *req.IPAM
		}
		e.networks = append(e.networks, n)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(network.CreateResponse{ID: n.ID})
	case r.Method == http.MethodGet:
		n := e.network(strings.TrimPrefix(path, "/networks/"))
		if n == nil {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"network not found"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(n)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (e *engine) network(name string) *network.Inspect {
	for _, n := range e.networks {
		if n.Name == name {
			return n
		}
	}
	return nil
}

func (e *engine) networksNamed(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	count := 0
	for _, n := range e.networks {
		if n.Name == name {
			count++
		}
	}
	return count
}

// proxyNetwork is a compose bridge network with every setting a recreate has
// to bring back.
func proxyNetwork() *network.Inspect {
	return &network.Inspect{Network: network.Network{
		Name: "proxy", ID: strings.Repeat("1", 64), Driver: "bridge", Scope: "local",
		Internal: true, Attachable: true, EnableIPv4: true, EnableIPv6: true,
		IPAM: network.IPAM{Driver: "default", Config: []network.IPAMConfig{{
			Subnet:     netip.MustParsePrefix("172.30.0.0/16"),
			IPRange:    netip.MustParsePrefix("172.30.5.0/24"),
			Gateway:    netip.MustParseAddr("172.30.0.1"),
			AuxAddress: map[string]netip.Addr{"router": netip.MustParseAddr("172.30.0.2")},
		}}},
		Options: map[string]string{"com.docker.network.bridge.name": "br-proxy"},
		Labels:  map[string]string{"com.docker.compose.network": "proxy", "com.docker.compose.project": "web"},
	}}
}

func proxySpec() model.NetworkSpec {
	return model.NetworkSpec{
		Name: "proxy", Driver: "bridge", Internal: true, Attachable: true, EnableIPv6: true, IPAMDriver: "default",
		IPAM: []model.IPAMPool{{
			Subnet: "172.30.0.0/16", IPRange: "172.30.5.0/24", Gateway: "172.30.0.1",
			AuxAddresses: map[string]string{"router": "172.30.0.2"},
		}},
		Options: map[string]string{"com.docker.network.bridge.name": "br-proxy"},
		Labels:  map[string]string{"com.docker.compose.network": "proxy", "com.docker.compose.project": "web"},
	}
}

// attachedTo is a running container attached to the networks nets.
func attachedTo(id, name string, mode string, nets ...string) *container.InspectResponse {
	c := running(id, name, container.HostConfig{NetworkMode: container.NetworkMode(mode)})
	c.NetworkSettings = &container.NetworkSettings{Networks: map[string]*network.EndpointSettings{}}
	for _, n := range nets {
		c.NetworkSettings.Networks[n] = &network.EndpointSettings{}
	}
	return c
}

func TestInspectRecordsTheUserDefinedNetworksItIsOn(t *testing.T) {
	e, c := newEngine(t, attachedTo(strings.Repeat("f", 64), "web", "proxy", "proxy", "bridge"))
	e.networks = []*network.Inspect{proxyNetwork(), {Network: network.Network{Name: "bridge", Driver: "bridge"}}}

	in, err := c.Inspect(t.Context(), "web")
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.NetworkSpec{proxySpec()}; !reflect.DeepEqual(in.NetworkSpecs, want) {
		t.Fatalf("network specs = %+v, want %+v", in.NetworkSpecs, want)
	}
}

func TestInspectRecordsNoSpecForDockersOwnNetworks(t *testing.T) {
	for _, mode := range []string{"bridge", "host", "none"} {
		t.Run(mode, func(t *testing.T) {
			e, c := newEngine(t, attachedTo(strings.Repeat("f", 64), "web", mode, mode))
			e.networks = []*network.Inspect{{Network: network.Network{Name: mode, Driver: mode}}}

			in, err := c.Inspect(t.Context(), "web")
			if err != nil {
				t.Fatal(err)
			}
			if in.NetworkSpecs != nil {
				t.Fatalf("network specs = %+v, want none for Docker's own %s network", in.NetworkSpecs, mode)
			}
		})
	}
}

func TestCreateNetworkMakesItAsRecorded(t *testing.T) {
	e, c := newEngine(t)

	if err := c.CreateNetwork(t.Context(), proxySpec()); err != nil {
		t.Fatal(err)
	}
	got := e.network("proxy")
	if got == nil {
		t.Fatalf("no network proxy was created, calls = %v", e.calls)
	}
	want := proxyNetwork().Network
	want.ID, want.Scope, want.EnableIPv4 = got.ID, "", false
	if !reflect.DeepEqual(got.Network, want) {
		t.Fatalf("created %+v, want %+v", got.Network, want)
	}
}

func TestCreateNetworkLeavesANetworkTheHostHas(t *testing.T) {
	e, c := newEngine(t)
	e.networks = []*network.Inspect{{Network: network.Network{Name: "proxy", Driver: "bridge"}}}
	e.duplicates = true

	if err := c.CreateNetwork(t.Context(), proxySpec()); err != nil {
		t.Fatal(err)
	}
	if n := e.networksNamed("proxy"); n != 1 {
		t.Fatalf("%d networks named proxy, want the one the host had", n)
	}
}

func TestCreateNetworkTakesAlreadyExistsAsMade(t *testing.T) {
	e, c := newEngine(t)
	e.createdElsewhere = "proxy"

	if err := c.CreateNetwork(t.Context(), proxySpec()); err != nil {
		t.Fatalf("err = %v, want Docker's already exists to count as made", err)
	}
}

func TestCreateNetworkReportsDockersRefusal(t *testing.T) {
	e, c := newEngine(t)
	e.netRefusal = "Pool overlaps with other one on this address space"

	err := c.CreateNetwork(t.Context(), proxySpec())
	if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), "Pool overlaps") {
		t.Fatalf("err = %v, want the network named with Docker's refusal", err)
	}
}

// Containers on one network can be restored side by side, and a daemon
// before API 1.44 would make a second network by the same name.
func TestCreateNetworkMakesANetworkOnceWhenRestoresRace(t *testing.T) {
	e, c := newEngine(t)
	e.duplicates = true
	e.createDelay = 50 * time.Millisecond

	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Go(func() { errs <- c.CreateNetwork(t.Context(), proxySpec()) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := e.networksNamed("proxy"); n != 1 {
		t.Fatalf("%d networks named proxy, want one", n)
	}
}
