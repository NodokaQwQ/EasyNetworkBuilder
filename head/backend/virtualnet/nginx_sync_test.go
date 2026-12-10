package virtualnet

import (
	"errors"
	"testing"
	"time"
)

func TestNginxSyncStateKeepsLastSuccessAndScopesHostIdentity(t *testing.T) {
	db := serviceTestDB(t)
	if err := db.AutoMigrate(&NginxSync{}); err != nil {
		t.Fatal(err)
	}
	host := Profile{PeerID: "fixture", Address: "192.0.2.10", Port: 22, Username: "root", Fingerprint: "fixture"}
	state, err := LoadNginxSync(db, host)
	if err != nil || state.Minutes != 0 || state.SyncedAt != nil {
		t.Fatalf("unexpected initial state: %+v, %v", state, err)
	}
	state.Minutes = 1
	state.Record([]NginxConfigFile{{Path: "/etc/nginx/nginx.conf"}}, nil)
	lastSuccess := *state.SyncedAt
	state.Record(nil, errors.New("unreachable"))
	if err := SaveNginxSync(db, state); err != nil {
		t.Fatal(err)
	}
	stored, err := LoadNginxSync(db, host)
	if err != nil || stored.Error != "unreachable" || len(stored.Files) != 1 || !lastSuccess.Equal(*stored.SyncedAt) {
		t.Fatalf("failed sync replaced the last success: %+v, %v", stored, err)
	}
	if stored.NextScan == nil || stored.NextScan.Sub(*stored.Attempted) != 5*time.Minute {
		t.Fatalf("unexpected retry deadline: %+v", stored)
	}
	stored.Record([]NginxConfigFile{}, nil)
	stored.Minutes = 0
	if err := SaveNginxSync(db, stored); err != nil {
		t.Fatal(err)
	}
	stored, err = LoadNginxSync(db, host)
	if err != nil || stored.NextScan != nil || stored.Error != "" || len(stored.Files) != 0 {
		t.Fatalf("successful sync did not remove deleted files or clear the error: %+v, %v", stored, err)
	}
	host.Fingerprint = "new-fingerprint"
	reset, err := LoadNginxSync(db, host)
	if err != nil || reset.SyncedAt != nil || reset.Minutes != 0 {
		t.Fatalf("new host inherited sync state: %+v, %v", reset, err)
	}
}
