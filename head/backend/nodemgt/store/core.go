package store

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) CoreProfiles(node string) ([]models.CoreProfile, error) {
	rows := []models.CoreProfile{}
	q := s.db
	if node != "" {
		q = q.Where("node_uuid = ?", node)
	}
	err := q.Order("node_uuid, core").Find(&rows).Error
	return rows, err
}

func (s *Store) SaveCoreCommand(profile models.CoreProfile, cmd *models.ControlCommand) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var active int64
		if err := tx.Model(&models.ControlCommand{}).Where("node_uuid = ? AND kind = ? AND status IN ?", profile.NodeUUID, "coreConfigure", []string{models.CmdPending, models.CmdSent}).Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return fmt.Errorf("%w: core change already pending", ErrConflict)
		}
		if err := New(tx).EnqueueCommand(cmd); err != nil {
			return err
		}
		profile.OperationID = cmd.OperationID
		profile.UpdatedAt = now()
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "node_uuid"}, {Name: "core"}}, DoUpdates: clause.AssignmentColumns([]string{"mode", "version", "auto_upgrade", "operation_id", "updated_at"})}).Create(&profile).Error
	})
}

func (s *Store) SaveCoreStatus(node string, raw json.RawMessage) error {
	if len(raw) > 64<<10 {
		return ErrInvalid
	}
	var rows []struct {
		Core string `json:"core"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	var objects []json.RawMessage
	_ = json.Unmarshal(raw, &objects)
	if len(rows) > 2 {
		return ErrInvalid
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for i, r := range rows {
			if r.Core != "xray" && r.Core != "sing-box" {
				return ErrInvalid
			}
			at := time.Now().UTC()
			p := models.CoreProfile{NodeUUID: node, Core: r.Core, Mode: "embedded", StatusJSON: string(objects[i]), ReportedAt: &at}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "node_uuid"}, {Name: "core"}}, DoUpdates: clause.AssignmentColumns([]string{"status_json", "reported_at"})}).Create(&p).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
