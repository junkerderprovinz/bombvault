package dockercli

import (
	"context"
	"fmt"
	"log"
	"net/netip"
	"slices"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/junkerderprovinz/bombvault/internal/model"
)

// CreateNetwork creates the network spec describes unless this host has one
// by its name. Containers that share a network can be restored side by side:
// creates take turns, since a daemon before API 1.44 makes a second network
// by a name it has, and Docker answering that the network exists counts as
// made.
func (c *Client) CreateNetwork(ctx context.Context, spec model.NetworkSpec) error {
	c.netMu.Lock()
	defer c.netMu.Unlock()
	have, err := c.Networks(ctx)
	if err != nil {
		return err
	}
	if slices.Contains(have, spec.Name) {
		return nil
	}
	opts, err := networkCreateOptions(spec)
	if err != nil {
		return fmt.Errorf("dockercli: create network %q: %w", spec.Name, err)
	}
	if _, err := c.api.NetworkCreate(ctx, spec.Name, opts); err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("dockercli: create network %q: %w", spec.Name, err)
	}
	return nil
}

// networkCreateOptions turns a recorded spec back into a create request.
func networkCreateOptions(spec model.NetworkSpec) (client.NetworkCreateOptions, error) {
	ipam := &network.IPAM{Driver: spec.IPAMDriver}
	for _, pool := range spec.IPAM {
		var cfg network.IPAMConfig
		var err error
		if cfg.Subnet, err = parsePrefix(pool.Subnet); err != nil {
			return client.NetworkCreateOptions{}, err
		}
		if cfg.IPRange, err = parsePrefix(pool.IPRange); err != nil {
			return client.NetworkCreateOptions{}, err
		}
		if cfg.Gateway, err = parseAddr(pool.Gateway); err != nil {
			return client.NetworkCreateOptions{}, err
		}
		for host, a := range pool.AuxAddresses {
			addr, err := netip.ParseAddr(a)
			if err != nil {
				return client.NetworkCreateOptions{}, err
			}
			if cfg.AuxAddress == nil {
				cfg.AuxAddress = map[string]netip.Addr{}
			}
			cfg.AuxAddress[host] = addr
		}
		ipam.Config = append(ipam.Config, cfg)
	}
	return client.NetworkCreateOptions{
		Driver: spec.Driver, Internal: spec.Internal, Attachable: spec.Attachable, EnableIPv6: &spec.EnableIPv6,
		IPAM: ipam, Options: spec.Options, Labels: spec.Labels,
	}, nil
}

// parsePrefix reads a prefix back, "" as unset.
func parsePrefix(s string) (netip.Prefix, error) {
	if s == "" {
		return netip.Prefix{}, nil
	}
	return netip.ParsePrefix(s)
}

// networkSpecs records how to create each user-defined network of the
// container name again. A network Docker cannot inspect is left out, and its
// restore goes as for a definition that records none.
func (c *Client) networkSpecs(ctx context.Context, name string, eps []model.NetworkEndpoint) []model.NetworkSpec {
	var specs []model.NetworkSpec
	for _, ep := range eps {
		if predefinedNetwork(ep.Name) {
			continue
		}
		res, err := c.api.NetworkInspect(ctx, ep.Name, client.NetworkInspectOptions{})
		if err != nil {
			log.Printf("dockercli: inspect %q: read network %q (continuing): %v", name, ep.Name, err)
			continue
		}
		specs = append(specs, networkSpecOf(res.Network.Network))
	}
	return specs
}

// predefinedNetwork reports the networks Docker makes on every host.
func predefinedNetwork(name string) bool {
	return name == "bridge" || name == "host" || name == "none"
}

// networkSpecOf keeps what a create needs of an inspected network. EnableIPv4
// is left out: a daemon before API 1.47 does not report it.
func networkSpecOf(n network.Network) model.NetworkSpec {
	spec := model.NetworkSpec{
		Name: n.Name, Driver: n.Driver, Internal: n.Internal, Attachable: n.Attachable, EnableIPv6: n.EnableIPv6,
		IPAMDriver: n.IPAM.Driver, Options: n.Options, Labels: n.Labels,
	}
	for _, cfg := range n.IPAM.Config {
		pool := model.IPAMPool{Subnet: prefixString(cfg.Subnet), IPRange: prefixString(cfg.IPRange), Gateway: addrString(cfg.Gateway)}
		for host, addr := range cfg.AuxAddress {
			if pool.AuxAddresses == nil {
				pool.AuxAddresses = map[string]string{}
			}
			pool.AuxAddresses[host] = addr.String()
		}
		spec.IPAM = append(spec.IPAM, pool)
	}
	return spec
}

// prefixString renders p the way the daemon writes it, "" when it is unset.
func prefixString(p netip.Prefix) string {
	if !p.IsValid() {
		return ""
	}
	return p.String()
}
