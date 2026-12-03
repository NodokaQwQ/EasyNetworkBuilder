package virtualnet

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// WorkspaceProfileForNode requires an explicit, unique deployment association.
// Never guess an SSH identity from a display name or a reported public IP.
func WorkspaceProfileForNode(db *gorm.DB, uuid string) (Profile, error) {
	if uuid == "" {
		return Profile{}, errors.New("Node UUID is required")
	}
	var profiles []Profile
	if err := db.Where("node_uuid = ?", uuid).Limit(2).Find(&profiles).Error; err != nil {
		return Profile{}, errors.New("could not read Node SSH association")
	}
	if len(profiles) != 1 {
		return Profile{}, errors.New("configure a unique Node SSH association in Virtual Network first")
	}
	if !profiles[0].CredentialsPresent() {
		return Profile{}, errors.New("configure SSH credentials first")
	}
	return profiles[0], nil
}

// WorkspaceSSHProfile only changes the in-memory dial endpoint. Bootstrap SSH
// settings and deployment sudo are not rewritten or used by the workbench.
// The independently verified host key, port and login identity stay mandatory.
func WorkspaceSSHProfile(ctx context.Context, p Profile) (Profile, error) {
	if p.PeerID == HeadHostPeerID {
		if _, err := HeadHostPeer(p); err != nil {
			return Profile{}, err
		}
		p.Sudo = false
		p.SudoPassword = ""
		return p, nil
	}
	address := p.Address
	if p.HostID != "" {
		address = p.VirtualIPv4
	}
	if !validHostName(address, true) {
		return Profile{}, errors.New("a current remote EasyTier virtual address is required")
	}
	if _, err := FindPeer(ctx, p.PeerID, address); err != nil {
		return Profile{}, err
	}
	p.Address = address
	p.Sudo = false
	p.SudoPassword = ""
	return p, nil
}
