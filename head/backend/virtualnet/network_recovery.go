package virtualnet

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/secretcrypt"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/gorm"
)

func AddressIsInCIDR(address, cidr string) bool {
	a, err := netip.ParseAddr(address)
	p, e := netip.ParsePrefix(cidr)
	return err != nil || e != nil || p.Contains(a)
}

type RecoveryTarget struct {
	ID     string
	HostID string
	Config string
	Digest string
}
type IdentityJournal struct {
	OldName   string
	OldSecret string
	NewName   string
	NewSecret string
	Targets   []RecoveryTarget
}

func SaveIdentityJournal(db *gorm.DB, old, next Network, transactions []ConfigTransaction, hosts []NetworkHost, digests []string) error {
	if len(transactions) != len(hosts) || len(transactions) != len(digests) {
		return errors.New("incomplete recovery journal targets")
	}
	j := IdentityJournal{OldName: old.Name, OldSecret: old.Secret, NewName: next.Name, NewSecret: next.Secret}
	for i, tx := range transactions {
		j.Targets = append(j.Targets, RecoveryTarget{ID: tx.ID, HostID: tx.Host.ID, Config: hosts[i].Config, Digest: digests[i]})
	}
	b, err := json.Marshal(j)
	if err != nil {
		return errors.New("could not encode identity journal")
	}
	sealed, err := secretcrypt.Seal(string(b))
	if err != nil {
		return errors.New("could not encrypt identity journal")
	}
	r := db.Model(&Network{}).Where("id = 1 AND revision = ? AND (recovery = '' OR recovery IS NULL)", old.Revision).Update("recovery", sealed)
	if r.Error != nil || r.RowsAffected != 1 {
		return errors.New("could not save identity recovery journal")
	}
	return nil
}

func LoadIdentityJournal(db *gorm.DB) (Network, IdentityJournal, error) {
	n, err := LoadNetwork(db)
	var j IdentityJournal
	if err != nil || n.Recovery == "" {
		return n, j, errors.New("no identity recovery journal")
	}
	text, err := secretcrypt.Open(n.Recovery)
	if err != nil || json.Unmarshal([]byte(text), &j) != nil {
		return n, j, errors.New("identity recovery journal unavailable")
	}
	return n, j, nil
}

func CommitIdentityJournal(db *gorm.DB, n Network, hosts []NetworkHost) error {
	return db.Transaction(func(db *gorm.DB) error {
		template := n.Template
		if template != "" {
			text, err := secretcrypt.Open(template)
			if err != nil {
				return errors.New("template unavailable during identity commit")
			}
			doc, err := DecodeNetworkTOML(text)
			if err != nil {
				return err
			}
			doc["network_identity"].(map[string]any)["network_name"] = n.Name
			b, err := toml.Marshal(doc)
			if err != nil {
				return errors.New("template identity rendering failed")
			}
			template, err = secretcrypt.Seal(string(b))
			if err != nil {
				return errors.New("template encryption failed")
			}
		}
		for _, h := range hosts {
			if err := ReconcileHostPeer(db, h); err != nil {
				return err
			}
			if db.Save(&h).Error != nil {
				return errors.New("could not persist member identity")
			}
			if db.Model(&Profile{}).Where("host_id = ?", h.ID).Update("virtual_ipv4", h.IPv4).Error != nil {
				return errors.New("could not persist linked member address")
			}
		}
		r := db.Model(&Network{}).Where("id = 1").Updates(map[string]any{"name": n.Name, "secret": n.Secret, "template": template, "revision": n.Revision, "recovery": ""})
		if r.Error != nil || r.RowsAffected != 1 {
			return errors.New("identity persistence failed; recovery journal retained")
		}
		return nil
	})
}

// EasyTier may generate a new peer ID on restart. Move the explicit host link,
// not its Node UUID or encrypted SSH credentials, and revoke old host grants.
func ReconcileHostPeer(db *gorm.DB, h NetworkHost) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return reconcileHostPeer(tx, h)
	})
}

func reconcileHostPeer(db *gorm.DB, h NetworkHost) error {
	var links []Profile
	if db.Where("host_id = ?", h.ID).Find(&links).Error != nil {
		return errors.New("could not read linked Node profiles")
	}
	for _, p := range links {
		if p.PeerID == h.PeerID {
			continue
		}
		var count int64
		if db.Model(&Profile{}).Where("peer_id = ?", h.PeerID).Count(&count).Error != nil || count != 0 {
			return errors.New("new peer ID already has a profile; refusing to overwrite Node association")
		}
		if err := movePeerPolicy(db, p.PeerID, h.PeerID); err != nil {
			return err
		}
		result := db.Model(&Profile{}).Where("peer_id = ? AND host_id = ?", p.PeerID, h.ID).Updates(map[string]any{"peer_id": h.PeerID, "virtual_ipv4": h.IPv4})
		if result.Error != nil || result.RowsAffected != 1 {
			return errors.New("could not reconcile restarted peer ID")
		}
	}
	return nil
}

// Only explicit recovery can override a commit marker. Used to restore all
// members when independent SSH commits partially succeeded.
func RecoverHostConfig(ctx context.Context, tx ConfigTransaction) error {
	p, err := BootstrapProfile(ctx, tx.Profile)
	if err != nil {
		return err
	}
	c, _, err := connect(ctx, p, false)
	if err != nil {
		return err
	}
	defer c.Close()
	return run(ctx, c, p, "set -eu\n"+transactionDirectory(tx.ID)+`
exec 9< "$enb_home/enb"
flock -x 9
test -d "$enb_tx" || exit 0
test -f "$enb_tx/rollback.sh" || exit 0
test ! -e "$enb_tx/rolled-back" || exit 0
if [ -e "$enb_home/enb/.et-edit-active" ]; then
  test "$(cat "$enb_home/enb/.et-edit-active")" = "$enb_tx"
fi
printf '%s\n' "$enb_tx" > "$enb_home/enb/.et-edit-active"
rm -f -- "$enb_tx/committed"; sh "$enb_tx/rollback.sh" "$enb_tx"`, "")
}
