package store

import (
	"encoding/json"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
)

func TestCoreStatusAndDesiredStateAreIndependent(t *testing.T) {
	s := testDB(t)
	status := json.RawMessage(`[{"core":"xray","mode":"embedded","version":"old","warnings":[]}]`)
	if err := s.SaveCoreStatus("n", status); err != nil {
		t.Fatal(err)
	}
	cmd := &models.ControlCommand{NodeUUID: "n", Kind: "coreConfigure", PayloadJSON: `{"mode":"upstream"}`}
	if err := s.SaveCoreCommand(models.CoreProfile{NodeUUID: "n", Core: "xray", Mode: "upstream", Version: "v26.11.9"}, cmd); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCoreStatus("n", status); err != nil {
		t.Fatal(err)
	}
	rows, err := s.CoreProfiles("n")
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if rows[0].Mode != "upstream" || rows[0].Version != "v26.11.9" || rows[0].StatusJSON == "" {
		t.Fatal("report overwrote desired state")
	}
	if err = s.SaveCoreCommand(models.CoreProfile{NodeUUID: "n", Core: "xray"}, &models.ControlCommand{NodeUUID: "n", Kind: "coreConfigure"}); err == nil {
		t.Fatal("concurrent switch accepted")
	}
	if err = s.SaveCoreStatus("n", json.RawMessage(`[{"core":"bad"}]`)); err == nil {
		t.Fatal("unknown core report accepted")
	}
}
