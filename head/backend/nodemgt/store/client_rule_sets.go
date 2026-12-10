package store

import (
	"errors"
	"fmt"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/rulescfg"
	"gorm.io/gorm"
)

func (s *Store) ListClientRuleSets() ([]models.ClientRuleSet, error) {
	rows := []models.ClientRuleSet{}
	err := s.db.Order("name ASC, id ASC").Find(&rows).Error
	return rows, err
}
func (s *Store) GetClientRuleSet(id string) (*models.ClientRuleSet, error) {
	var row models.ClientRuleSet
	err := s.db.First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrNotFound
	}
	return &row, err
}

func (s *Store) UpsertClientRuleSet(row *models.ClientRuleSet) error {
	row.Name = strings.TrimSpace(row.Name)
	if row.Name == "" || len(row.Name) > 100 {
		return fmt.Errorf("%w: rule set name required (maximum 100 bytes)", ErrInvalid)
	}
	entries, err := rulescfg.ParseEntries(strings.Join(row.Entries, "\n"), row.Behavior)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	row.Entries = entries
	if row.SourceURL != "" {
		if err := rulescfg.PublicURL(row.SourceURL); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	if row.ID == "" {
		row.ID, row.Revision, row.CreatedAt, row.UpdatedAt = newID(), 1, now(), now()
		return s.db.Create(row).Error
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		old, err := New(tx).GetClientRuleSet(row.ID)
		if err != nil {
			return err
		}
		// Changing a referenced set's dialect would alter rule meaning.
		if old.Behavior != row.Behavior {
			refs, err := New(tx).ClientRuleSetReferences(row.ID)
			if err != nil {
				return err
			}
			if len(refs) > 0 {
				return fmt.Errorf("%w: referenced rule set behavior cannot change", ErrConflict)
			}
		}
		row.CreatedAt, row.UpdatedAt, row.Revision = old.CreatedAt, now(), old.Revision+1
		if err := tx.Save(row).Error; err != nil {
			return err
		}
		refs, err := New(tx).ClientRuleSetReferences(row.ID)
		if err != nil {
			return err
		}
		for _, tpl := range refs {
			if _, err := New(tx).ExpandClientRuleSets(tpl); err != nil {
				return fmt.Errorf("%w: rule set cannot be applied to template %s: %v", ErrInvalid, tpl.Name, err)
			}
		}
		return nil
	})
}

func (s *Store) ClientRuleSetReferences(id string) ([]models.SubscriptionTemplate, error) {
	rows, err := s.ListSubscriptionTemplates()
	if err != nil {
		return nil, err
	}
	refs := []models.SubscriptionTemplate{}
	for _, row := range rows {
		if strings.Contains(row.Content, id) {
			refs = append(refs, row)
		}
	}
	return refs, nil
}

func (s *Store) DeleteClientRuleSet(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		refs, err := New(tx).ClientRuleSetReferences(id)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return fmt.Errorf("%w: remove rule set references from templates first", ErrConflict)
		}
		r := tx.Delete(&models.ClientRuleSet{}, "id = ?", id)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Store) ExpandClientRuleSets(tpl models.SubscriptionTemplate) (models.SubscriptionTemplate, error) {
	// Most templates have no library references, so retain their original bytes.
	if !strings.Contains(tpl.Content, rulescfg.ReferenceKey) && !strings.Contains(tpl.Content, rulescfg.ReferencePrefix) {
		return tpl, nil
	}
	content, err := rulescfg.Expand(tpl.Kind, tpl.Content, func(id string) (rulescfg.RuleSet, error) {
		row, err := s.GetClientRuleSet(id)
		if err != nil {
			return rulescfg.RuleSet{}, fmt.Errorf("custom rule set unavailable: %w", err)
		}
		return rulescfg.RuleSet{Behavior: row.Behavior, Entries: row.Entries}, nil
	})
	if err != nil {
		return tpl, err
	}
	tpl.Content = content
	return tpl, nil
}
