package subhttp

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/store"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/subtpl"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestShadowrocketExplicitAndAutomaticNodesStaySeparateFromConfiguration(t *testing.T) {
	st, row := subscriptionFixture(t)
	row.Format = "shadowrocket"
	require.NoError(t, st.UpsertSubscription(&row))
	for _, req := range []GenerateRequest{{}, {Target: "shadowrocket"}, {Format: "shadowrocket"}} {
		doc, err := Generate(st, row, req)
		require.NoError(t, err)
		links, err := base64.StdEncoding.DecodeString(doc.Body)
		require.NoError(t, err)
		require.Contains(t, string(links), "allowed.example.com")
		require.NotContains(t, string(links), "forbidden.example.com")
		require.NotContains(t, string(links), "[Rule]")
	}
	row.AutoDetect = true
	require.NoError(t, st.UpsertSubscription(&row))
	w := publicSubscription(st, row.Token, "", "Shadowrocket/2")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "v2ray", w.Header().Get("X-Subscription-Client"))
	w = publicSubscription(st, row.Token, "?target=shadowrocket-config&format=clash", "Shadowrocket/2")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "shadowrocket-config", w.Header().Get("X-Subscription-Client"))
	require.Contains(t, w.Header().Get("Content-Disposition"), "shadowrocket.conf")
	require.Contains(t, w.Header().Get("Content-Type"), "text/plain")
	require.Contains(t, w.Body.String(), "[Rule]")
	require.NotContains(t, w.Body.String(), "test-password")
}

func TestShadowrocketConfigurationBindingsUpdatesAndIsolation(t *testing.T) {
	st, row := subscriptionFixture(t)
	plan := models.Plan{Name: "configuration-plan"}
	require.NoError(t, st.UpsertPlan(&plan))
	require.NoError(t, st.SaveAssignment(&models.Assignment{UserID: row.UserID, PlanID: plan.ID, StartsAt: time.Now().Add(-time.Minute), OperationID: uuid.NewString()}))
	var last models.SubscriptionTemplate
	for _, scope := range []string{"global", "plan", "subscription"} {
		tpl := subtpl.DefaultTemplate("shadowrocket")
		tpl.ID, tpl.Name = "", scope
		tpl.Content = "# " + scope + "\r\n" + strings.ReplaceAll(tpl.Content, "\n", "\r\n")
		require.NoError(t, st.UpsertSubscriptionTemplate(&tpl))
		scopeID := map[string]string{"global": "", "plan": plan.ID, "subscription": row.ID}[scope]
		require.NoError(t, st.SetSubscriptionTemplateBinding(&models.SubscriptionTemplateBinding{Scope: scope, ScopeID: scopeID, Client: "shadowrocket-config", TemplateID: tpl.ID}))
		doc, err := Generate(st, row, GenerateRequest{Target: "shadowrocket-config"})
		require.NoError(t, err)
		require.Equal(t, tpl.Content, doc.Body)
		require.Equal(t, tpl.ID, doc.TemplateID)
		last = tpl
	}
	// Loading a configuration must not fetch external node subscriptions.
	var fetched atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetched.Add(1)
		_, _ = w.Write([]byte("trojan://external@node.example:443"))
	}))
	t.Cleanup(server.Close)
	require.NoError(t, st.ReplaceUserExtraLinks(row.UserID, []models.UserExtraLink{{Kind: models.ExtraLinkKindSubscription, Value: server.URL, Enabled: true}}))
	row.ExtraURLs = server.URL
	require.NoError(t, st.UpsertSubscription(&row))
	last.Content += "DOMAIN-SUFFIX,updated.example,DIRECT\r\n"
	require.NoError(t, st.UpsertSubscriptionTemplate(&last))
	w := publicSubscription(st, row.Token, "?target=shadowrocket-config", "")
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, last.Content, w.Body.String())
	require.Zero(t, fetched.Load())
	links, err := st.ListUserExtraLinks(row.UserID)
	require.NoError(t, err)
	require.Len(t, links, 1)
	require.Nil(t, links[0].LastFetchAt)
	require.Empty(t, links[0].LastFetchError)
	require.ErrorIs(t, st.DeleteSubscriptionTemplate(last.ID), store.ErrConflict)
	require.ErrorIs(t, st.SetSubscriptionTemplateBinding(&models.SubscriptionTemplateBinding{Scope: "global", Client: "mihomo", TemplateID: last.ID}), store.ErrInvalid)
	require.NoError(t, st.SetSubscriptionTemplateBinding(&models.SubscriptionTemplateBinding{Scope: "subscription", ScopeID: row.ID, Client: "shadowrocket-config"}))
	w = publicSubscription(st, row.Token, "?target=shadowrocket-config", "")
	require.Contains(t, w.Body.String(), "# plan")
	// Another account receives only the global binding.
	user := models.NodeUser{Username: "configuration-other", Status: models.UserActive}
	require.NoError(t, st.UpsertUser(&user))
	other, err := st.EnsureSubscription(user.ID)
	require.NoError(t, err)
	w = publicSubscription(st, other.Token, "?target=shadowrocket-config", "")
	require.Contains(t, w.Body.String(), "# global")
	require.NotContains(t, w.Body.String(), "# plan")
	wrong := subtpl.DefaultTemplate("clash")
	_, err = Generate(st, row, GenerateRequest{Target: "shadowrocket-config", Template: &wrong})
	require.ErrorIs(t, err, store.ErrInvalid)
}

func TestShadowrocketConfigurationRejectsInactiveAndRevokedSubscriptions(t *testing.T) {
	st, row := subscriptionFixture(t)
	query := "?target=shadowrocket-config"
	assertDenied := func(token string) {
		t.Helper()
		w := publicSubscription(st, token, query, "Shadowrocket/2")
		require.Equal(t, http.StatusNotFound, w.Code)
		require.NotContains(t, w.Body.String(), "[Rule]")
		require.Empty(t, w.Header().Get("Content-Disposition"))
	}
	assertDenied("invalid-token")
	row.Enabled = false
	require.NoError(t, st.UpsertSubscription(&row))
	assertDenied(row.Token)
	row.Enabled = true
	require.NoError(t, st.UpsertSubscription(&row))
	require.NoError(t, st.SetUserStatus(row.UserID, models.UserDisabled))
	assertDenied(row.Token)
	require.NoError(t, st.SetUserStatus(row.UserID, models.UserActive))
	past := time.Now().Add(-time.Minute)
	require.NoError(t, st.DB().Model(&models.NodeUser{}).Where("id = ?", row.UserID).Update("expires_at", past).Error)
	assertDenied(row.Token)
	require.NoError(t, st.DB().Model(&models.NodeUser{}).Where("id = ?", row.UserID).Updates(map[string]any{"expires_at": nil, "status": models.UserActive}).Error)
	oldToken := row.Token
	row.Token = "rotated-test-token"
	require.NoError(t, st.UpsertSubscription(&row))
	assertDenied(oldToken)
	require.Equal(t, http.StatusOK, publicSubscription(st, row.Token, query, "").Code)
}

func TestLibraryRuleSetUpdatesReachBothAuthorizedSubscriptionFormats(t *testing.T) {
	st, row := subscriptionFixture(t)
	set := models.ClientRuleSet{Name: "Shared sites", Behavior: "domain", Entries: []string{"+.example.test"}}
	require.NoError(t, st.UpsertClientRuleSet(&set))
	for _, kind := range []string{"clash", "shadowrocket"} {
		tpl := subtpl.DefaultTemplate(kind)
		tpl.ID = ""
		tpl.Name = kind + " library"
		client := "mihomo"
		if kind == "clash" {
			tpl.Content += "\nrule-providers:\n  sites: {type: inline, behavior: domain, x-enb-rule-set: " + set.ID + ", payload: []}\n"
			tpl.Content = strings.Replace(tpl.Content, "  - MATCH,PROXY", "  - RULE-SET,sites,DIRECT\n  - MATCH,PROXY", 1)
		} else {
			client = "shadowrocket-config"
			tpl.Content = strings.Replace(tpl.Content, "FINAL,PROXY", "RULE-SET,enb:"+set.ID+",DIRECT\nFINAL,PROXY", 1)
		}
		require.NoError(t, st.UpsertSubscriptionTemplate(&tpl))
		require.NoError(t, st.SetSubscriptionTemplateBinding(&models.SubscriptionTemplateBinding{Scope: "global", Client: client, TemplateID: tpl.ID}))
	}
	for _, client := range []string{"mihomo", "shadowrocket-config"} {
		w := publicSubscription(st, row.Token, "?target="+client, "")
		require.Equal(t, 200, w.Code)
		require.Contains(t, w.Body.String(), "example.test")
		require.NotContains(t, w.Body.String(), set.ID)
	}
	set.Entries = append(set.Entries, "new.example")
	require.NoError(t, st.UpsertClientRuleSet(&set))
	for _, client := range []string{"mihomo", "shadowrocket-config"} {
		w := publicSubscription(st, row.Token, "?target="+client, "")
		require.Equal(t, 200, w.Code)
		require.Contains(t, w.Body.String(), "new.example")
		require.NotContains(t, w.Body.String(), "x-enb-rule-set")
	}
}
