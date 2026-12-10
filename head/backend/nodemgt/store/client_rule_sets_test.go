package store

import (
	"strings"
	"testing"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/rulescfg"
	"github.com/stretchr/testify/require"
)

func TestCustomRuleSetsPersistUpdateReferencesAndProtectDeletion(t *testing.T) {
	st := testDB(t)
	row := models.ClientRuleSet{Name: "My sites", Behavior: "domain", Entries: []string{"+.example.test", "+.example.test"}, SourceURL: "https://public.example/rules"}
	require.NoError(t, st.UpsertClientRuleSet(&row))
	require.Len(t, row.Entries, 1)
	loaded, err := st.GetClientRuleSet(row.ID)
	require.NoError(t, err)
	require.Equal(t, row.Entries, loaded.Entries)
	tpl := models.SubscriptionTemplate{Name: "Uses library", Kind: "clash", Content: "rule-providers:\n  local: {type: inline, behavior: domain, x-enb-rule-set: " + row.ID + ", payload: []}\nrules: ['RULE-SET,local,DIRECT', 'MATCH,PROXY']\n"}
	require.NoError(t, st.UpsertSubscriptionTemplate(&tpl))
	require.ErrorIs(t, st.DeleteClientRuleSet(row.ID), ErrConflict)
	row.Entries = append(row.Entries, "api.new.example")
	require.NoError(t, st.UpsertClientRuleSet(&row))
	require.Equal(t, uint64(2), row.Revision)
	expanded, err := st.ExpandClientRuleSets(tpl)
	require.NoError(t, err)
	require.Contains(t, expanded.Content, "api.new.example")
	require.NotContains(t, expanded.Content, rulescfg.ReferenceKey)
	stored, err := st.GetSubscriptionTemplate(tpl.ID)
	require.NoError(t, err)
	require.Contains(t, stored.Content, rulescfg.ReferenceKey)
	row.Behavior = "ipcidr"
	row.Entries = []string{"192.0.2.0/24"}
	require.ErrorIs(t, st.UpsertClientRuleSet(&row), ErrConflict)
	require.NoError(t, st.DeleteSubscriptionTemplate(tpl.ID))
	require.NoError(t, st.DeleteClientRuleSet(row.ID))
	_, err = st.GetClientRuleSet(row.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

func TestIncompatibleRuleSetUpdateRollsBackForReferencedClients(t *testing.T) {
	st := testDB(t)
	row := models.ClientRuleSet{Name: "Common", Behavior: "classical", Entries: []string{"DOMAIN,example.test"}}
	require.NoError(t, st.UpsertClientRuleSet(&row))
	for _, kind := range []string{"clash", "shadowrocket"} {
		content := "[General]\n[Rule]\nRULE-SET,enb:" + row.ID + ",DIRECT\n"
		if kind == "clash" {
			content = "rule-providers:\n  a: {type: inline, behavior: classical, x-enb-rule-set: " + row.ID + "}\n"
		}
		tpl := models.SubscriptionTemplate{Name: kind, Kind: kind, Content: content}
		require.NoError(t, st.UpsertSubscriptionTemplate(&tpl))
	}
	row.Entries = []string{"GEOSITE,cn"}
	require.ErrorIs(t, st.UpsertClientRuleSet(&row), ErrInvalid)
	loaded, err := st.GetClientRuleSet(row.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"DOMAIN,example.test"}, loaded.Entries)
	require.Equal(t, uint64(1), loaded.Revision)
	row.Entries = []string{"USER-AGENT,Apple*"}
	require.ErrorIs(t, st.UpsertClientRuleSet(&row), ErrInvalid)
	_, err = st.ExpandClientRuleSets(models.SubscriptionTemplate{Kind: "shadowrocket", Content: strings.ReplaceAll("[General]\n[Rule]\nRULE-SET,enb:MISSING,DIRECT", "MISSING", "unknown")})
	require.Error(t, err)
}
