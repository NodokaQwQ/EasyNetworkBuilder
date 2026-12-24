package store

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	maxUsageDedupAcks  = 32
	legacyUsageHeadTag = "__legacy_usage_head__"
)

func usageDedupOps(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var ops []string
	if err := json.Unmarshal([]byte(raw), &ops); err != nil {
		return nil, err
	}
	return ops, nil
}

func encodeUsageDedupOps(ops []string) (string, error) {
	out := make([]string, 0, maxUsageDedupAcks)
	seen := map[string]struct{}{}
	for _, op := range ops {
		if op == "" {
			continue
		}
		if _, ok := seen[op]; ok {
			continue
		}
		seen[op] = struct{}{}
		out = append(out, op)
		if len(out) == maxUsageDedupAcks {
			break
		}
	}
	raw, err := json.Marshal(out)
	return string(raw), err
}

func usageDedupContains(ops []string, opID string) bool {
	for _, op := range ops {
		if op == opID {
			return true
		}
	}
	return false
}

// AddUsageLedger atomically advances the bounded usage ACK head. It is kept
// separate from AddLedger so existing callers can use the legacy API while new
// node-aware callers provide the source node.
func (s *Store) AddUsageLedger(nodeUUID, userID, opID string, bytes int64) error {
	return s.AddUsageLedgerForBatch(nodeUUID, userID, "", opID, bytes)
}

// AddUsageLedgerForBatch is the node-aware entry point used by usage reports.
// The batch ID is metadata only; deduplication is by the opaque operation ID.
func (s *Store) AddUsageLedgerForBatch(nodeUUID, userID, batchID, opID string, bytes int64) error {
	userID = strings.TrimSpace(userID)
	nodeUUID = strings.TrimSpace(nodeUUID)
	batchID = strings.TrimSpace(batchID)
	opID = strings.TrimSpace(opID)
	if userID == "" || opID == "" {
		return ErrInvalid
	}

	// Exact lookup covers rows written before the head columns existed.
	var oldCount int64
	if err := s.db.Model(&models.QuotaLedger{}).
		Where("user_id = ? AND reason = ? AND op_id = ?", userID, ledgerReasonUsageDedup, opID).
		Count(&oldCount).Error; err != nil {
		return err
	}
	if oldCount > 0 {
		return ErrConflict
	}

	var head models.QuotaLedger
	err := s.db.Where("user_id = ? AND reason = ? AND usage_node = ?", userID, ledgerReasonUsageDedup, nodeUUID).First(&head).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	ops := []string{}
	if err == nil {
		var decodeErr error
		ops, decodeErr = usageDedupOps(head.UsageAckOpsJSON)
		if decodeErr != nil {
			return decodeErr
		}
		if head.OpID == opID || usageDedupContains(ops, opID) {
			return ErrConflict
		}
	} else {
		head = models.QuotaLedger{ID: uuid.NewString(), UserID: userID, Reason: ledgerReasonUsageDedup}
	}
	if nodeUUID != "" {
		var legacyHead models.QuotaLedger
		if err := s.db.Where("user_id = ? AND reason = ? AND usage_node = ?", userID, ledgerReasonUsageDedup, "").First(&legacyHead).Error; err == nil {
			legacyOps, decodeErr := usageDedupOps(legacyHead.UsageAckOpsJSON)
			if decodeErr != nil {
				return decodeErr
			}
			if legacyHead.OpID == opID || usageDedupContains(legacyOps, opID) {
				return ErrConflict
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
	}
	node := nodeUUID
	head.UsageNode = &node
	head.OpID = opID
	head.Delta = bytes
	head.UsageBatchID = batchID
	head.UsageAckOpsJSON, err = encodeUsageDedupOps(append([]string{opID}, ops...))
	if err != nil {
		return err
	}
	head.CreatedAt = now()
	if err := s.db.Save(&head).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	return nil
}

func (s *Store) compactLegacyUsageDedup() error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return New(tx).compactLegacyUsageDedupTx()
	})
}

func (s *Store) compactLegacyUsageDedupTx() error {
	var userIDs []string
	if err := s.db.Model(&models.QuotaLedger{}).
		Where("reason = ? AND usage_node IS NULL", ledgerReasonUsageDedup).
		Distinct("user_id").Pluck("user_id", &userIDs).Error; err != nil {
		return err
	}
	for _, userID := range userIDs {
		var legacy []models.QuotaLedger
		if err := s.db.Where("user_id = ? AND reason = ? AND usage_node IS NULL", userID, ledgerReasonUsageDedup).
			Order("created_at DESC, id DESC").Limit(maxUsageDedupAcks).Find(&legacy).Error; err != nil {
			return err
		}
		var head models.QuotaLedger
		err := s.db.Where("user_id = ? AND reason = ? AND usage_node = ?", userID, ledgerReasonUsageDedup, "").First(&head).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			head = models.QuotaLedger{ID: uuid.NewString(), UserID: userID, Reason: ledgerReasonUsageDedup}
		} else if err != nil {
			return err
		}
		ops, err := usageDedupOps(head.UsageAckOpsJSON)
		if err != nil {
			return err
		}
		for _, row := range legacy {
			ops = append(ops, row.OpID)
		}
		head.UsageNode = new(string)
		// Keep the compacted IDs in JSON. Use a unique marker because the old
		// OpID unique index also covers the newly created wildcard heads.
		head.OpID = "legacy-head:" + userID
		head.UsageBatchID = legacyUsageHeadTag
		head.UsageAckOpsJSON, err = encodeUsageDedupOps(ops)
		if err != nil {
			return err
		}
		head.CreatedAt = now()
		if err := s.db.Save(&head).Error; err != nil {
			return err
		}
	}
	for _, ids := range chunkStrings(userIDs, sqliteChunkSize) {
		if err := s.db.Where("user_id IN ? AND reason = ? AND usage_node IS NULL", ids, ledgerReasonUsageDedup).Delete(&models.QuotaLedger{}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ackedUsageOps(nodeUUID string, userIDs []string) ([]string, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	nodeUUID = strings.TrimSpace(nodeUUID)
	seen := map[string]struct{}{}
	acked := []string{}
	for _, chunk := range chunkStrings(userIDs, sqliteChunkSize) {
		var rows []models.QuotaLedger
		if err := s.db.Where("user_id IN ? AND reason = ? AND (usage_node = ? OR usage_node = ?)", chunk, ledgerReasonUsageDedup, nodeUUID, "").
			Order("created_at DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			ops, err := usageDedupOps(row.UsageAckOpsJSON)
			if err != nil {
				return nil, err
			}
			if row.OpID != "" && row.UsageBatchID != legacyUsageHeadTag {
				ops = append([]string{row.OpID}, ops...)
			}
			for _, op := range ops {
				if op != "" {
					if _, ok := seen[op]; !ok {
						seen[op] = struct{}{}
						acked = append(acked, op)
					}
				}
			}
		}
	}
	return acked, nil
}
