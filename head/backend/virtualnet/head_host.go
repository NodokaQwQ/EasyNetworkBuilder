package virtualnet

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
)

// HeadHostPeerID is a single, explicitly authorized management identity, not
// the EasyTier observer's local peer. It works before Head joins any overlay.
const HeadHostPeerID = "head:self"

// ResolveHeadHost pins the administrator's SSH endpoint to a numeric address.
// Local/loopback addresses are allowed ONLY through this dedicated identity;
// metadata/link-local services and ambiguous scoped addresses remain forbidden.
func ResolveHeadHost(ctx context.Context, p Profile) (Profile, error) {
	if p.PeerID != HeadHostPeerID || p.HostID != "" {
		return p, errors.New("explicit Head host identity required")
	}
	p.Address = strings.TrimSpace(p.Address)
	if !validHostName(p.Address, false) {
		return p, errors.New("invalid Head host SSH address")
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", p.Address)
	if err != nil || len(addresses) == 0 {
		return p, errors.New("SSH endpoint unreachable")
	}
	for _, a := range addresses {
		if !validHeadHostAddress(a) {
			return p, errors.New("Head host SSH cannot target unspecified, multicast or link-local services")
		}
	}
	p.Address = addresses[0].Unmap().String()
	return p, nil
}

func validHeadHostAddress(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && a.Zone() == "" && !a.IsUnspecified() && !a.IsMulticast() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast()
}

func HeadHostPeer(p Profile) (Peer, error) {
	a, err := netip.ParseAddr(p.Address)
	if p.PeerID != HeadHostPeerID || p.HostID != "" || err != nil || !validHeadHostAddress(a) {
		return Peer{}, errors.New("configure the explicitly authorized Head host SSH endpoint first")
	}
	return Peer{ID: HeadHostPeerID, Hostname: "Head host"}, nil
}
