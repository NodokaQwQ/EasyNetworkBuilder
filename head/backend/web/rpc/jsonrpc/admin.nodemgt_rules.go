package jsonrpc

import (
	"context"
	"strings"

	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/models"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/rulescfg"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/nodemgt/sub"
	"github.com/NodokaQwQ/EasyNetworkBuilder/head/backend/pkg/rpc"
)

func init() {
	reg("nodemgt.rules.inspect", nodemgtRulesInspect, "Inspect basic client settings, ordered rules and rule providers")
	reg("nodemgt.rules.apply", nodemgtRulesApply, "Apply form changes to an unsaved configuration while retaining advanced fields")
	reg("nodemgt.ruleset.list", nodemgtRuleSetList, "List custom client rule sets and template references")
	reg("nodemgt.ruleset.upsert", nodemgtRuleSetUpsert, "Save a custom client rule set")
	reg("nodemgt.ruleset.delete", nodemgtRuleSetDelete, "Delete an unreferenced client rule set")
	reg("nodemgt.ruleset.import", nodemgtRuleSetImport, "Read a public rule set into a draft without saving it")
}

func nodemgtRulesInspect(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	var p struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	cfg, err := rulescfg.Inspect(p.Kind, p.Content)
	if err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	sets, err := nodemgtST().ListClientRuleSets()
	if err != nil {
		return nil, nodemgtErr(err)
	}
	return map[string]any{"config": cfg, "rule_sets": sets}, nil
}

func nodemgtRulesApply(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	var p struct {
		Kind    string          `json:"kind"`
		Content string          `json:"content"`
		Change  rulescfg.Change `json:"change"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	content, err := rulescfg.Apply(p.Kind, p.Content, p.Change)
	if err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	if _, err := nodemgtST().ExpandClientRuleSets(models.SubscriptionTemplate{Kind: p.Kind, Content: content}); err != nil {
		return nil, nodemgtErr(err)
	}
	cfg, err := rulescfg.Inspect(p.Kind, content)
	if err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	return map[string]any{"content": content, "config": cfg}, nil
}

func nodemgtRuleSetList(ctx context.Context, _ *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	st := nodemgtST()
	sets, err := st.ListClientRuleSets()
	if err != nil {
		return nil, nodemgtErr(err)
	}
	refs := map[string]any{}
	for _, set := range sets {
		templates, err := st.ClientRuleSetReferences(set.ID)
		if err != nil {
			return nil, nodemgtErr(err)
		}
		names := []map[string]string{}
		for _, tpl := range templates {
			names = append(names, map[string]string{"id": tpl.ID, "name": tpl.Name})
		}
		refs[set.ID] = names
	}
	return map[string]any{"rule_sets": sets, "references": refs}, nil
}

func nodemgtRuleSetUpsert(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	var row models.ClientRuleSet
	if err := req.BindParams(&row); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	st := nodemgtST()
	if err := st.UpsertClientRuleSet(&row); err != nil {
		return nil, nodemgtErr(err)
	}
	_ = nodemgtAudit(ctx, st, "nodemgt.ruleset.upsert", row.ID, row.Name)
	return row, nil
}

func nodemgtRuleSetDelete(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	var p struct {
		ID string `json:"id"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	st := nodemgtST()
	if err := st.DeleteClientRuleSet(p.ID); err != nil {
		return nil, nodemgtErr(err)
	}
	_ = nodemgtAudit(ctx, st, "nodemgt.ruleset.delete", p.ID, "")
	return map[string]bool{"ok": true}, nil
}

func nodemgtRuleSetImport(ctx context.Context, req *rpc.JsonRpcRequest) (any, *rpc.JsonRpcError) {
	if err := denyAPIKey(ctx); err != nil {
		return nil, err
	}
	var p struct {
		URL      string `json:"url"`
		Behavior string `json:"behavior"`
	}
	if err := req.BindParams(&p); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	p.URL = strings.TrimSpace(p.URL)
	if err := rulescfg.PublicURL(p.URL); err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	content, err := sub.FetchPublicRuleText(ctx, p.URL)
	if err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	entries, err := rulescfg.ParseEntries(content, p.Behavior)
	if err != nil {
		return nil, rpc.MakeError(rpc.InvalidParams, err.Error(), nil)
	}
	return map[string]any{"entries": entries, "source_url": p.URL, "count": len(entries)}, nil
}
