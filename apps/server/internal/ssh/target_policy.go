package sshx

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

var errTargetDenied = errors.New("SSH target is not permitted by deployment policy")

// Embedded-address transition ranges can route an apparently allowed IPv6
// address to forbidden IPv4 infrastructure. Only native addresses are supported.
var targetTransitionRanges = []netip.Prefix{
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
}

// TargetPolicy is immutable after construction. Operator inventory must include
// protected infrastructure; applications cannot discover every provider network.
type TargetPolicy struct {
	allow  []netip.Prefix
	deny   []netip.Prefix
	ports  map[int]bool
	lookup func(context.Context, string) ([]net.IPAddr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
}

func NewTargetPolicy(allowCIDRs, denyCIDRs, ports string) (*TargetPolicy, error) {
	parse := func(raw string, allow bool) ([]netip.Prefix, error) {
		if strings.TrimSpace(raw) == "" || len(raw) > 16384 {
			return nil, errors.New("explicit SSH allow and deny CIDR inventories are required")
		}
		entries := strings.Split(raw, ",")
		if len(entries) > 256 {
			return nil, errors.New("too many SSH policy CIDRs")
		}
		result := make([]netip.Prefix, 0, len(entries))
		seen := map[netip.Prefix]bool{}
		for _, entry := range entries {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
			if err != nil || prefix != prefix.Masked() || prefix.Addr().Is4In6() || (allow && prefix.Bits() == 0) || seen[prefix] {
				return nil, errors.New("SSH policy requires unique canonical CIDRs; allow /0 is prohibited")
			}
			seen[prefix] = true
			result = append(result, prefix)
		}
		return result, nil
	}
	allow, err := parse(allowCIDRs, true)
	if err != nil {
		return nil, err
	}
	deny, err := parse(denyCIDRs, false)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(ports) == "" || len(ports) > 4096 {
		return nil, errors.New("explicit SSH allowed ports required")
	}
	allowedPorts := map[int]bool{}
	for _, entry := range strings.Split(ports, ",") {
		value := strings.TrimSpace(entry)
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != value || allowedPorts[port] {
			return nil, errors.New("SSH allowed ports must be unique integers from 1 to 65535")
		}
		allowedPorts[port] = true
	}
	return &TargetPolicy{allow: allow, deny: deny, ports: allowedPorts, lookup: net.DefaultResolver.LookupIPAddr, dial: (&net.Dialer{}).DialContext}, nil
}

func (p *TargetPolicy) permits(address netip.Addr) bool {
	if address.Zone() != "" {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return false
	}
	if address.Is4() {
		octets := address.As4()
		if octets[0] == 0 || octets[0] >= 240 {
			return false
		}
	}
	for _, prefix := range targetTransitionRanges {
		if prefix.Contains(address) {
			return false
		}
	}
	for _, prefix := range p.deny {
		if prefix.Contains(address) {
			return false
		}
	}
	for _, prefix := range p.allow {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

// dialTCP is the single raw-transport boundary for pooled, test and diagnostic
// connections. Resolve once and validate every answer before opening any socket.
func dialTCP(ctx context.Context, cfg Config) (net.Conn, error) {
	p := cfg.TargetPolicy
	if p == nil {
		return (&net.Dialer{}).DialContext(ctx, "tcp", cfg.Addr())
	}
	if !p.ports[cfg.Port] || strings.Contains(cfg.Host, "%") || p.lookup == nil || p.dial == nil {
		return nil, errTargetDenied
	}
	var addresses []net.IPAddr
	if literal, err := netip.ParseAddr(cfg.Host); err == nil {
		addresses = []net.IPAddr{{IP: net.IP(literal.AsSlice()), Zone: literal.Zone()}}
	} else {
		var err error
		addresses, err = p.lookup(ctx, cfg.Host)
		if err != nil || len(addresses) == 0 {
			return nil, errTargetDenied
		}
	}
	approved := make([]netip.Addr, 0, len(addresses))
	for _, answer := range addresses {
		address, ok := netip.AddrFromSlice(answer.IP)
		if !ok || answer.Zone != "" || !p.permits(address) {
			return nil, errTargetDenied
		}
		approved = append(approved, address.Unmap())
	}
	for _, address := range approved {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		connection, err := p.dial(ctx, "tcp", net.JoinHostPort(address.String(), strconv.Itoa(cfg.Port)))
		if err == nil {
			return connection, nil
		}
	}
	return nil, errors.New("SSH target connection failed")
}
