package provider

import (
	"context"
	"fmt"

	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"

	"github.com/chakrit/discform/tfplugin6"
)

// NewServer wraps a Provider as a tfplugin6.ProviderServer. Generic dispatch
// over p.Resources — each tfplugin6 RPC decodes the request payload, looks
// up the resource by TypeName, and invokes the matching method on the
// Resource interface.
func NewServer(p *Provider) tfplugin6.ProviderServer {
	return &server{p: p}
}

type server struct {
	tfplugin6.UnimplementedProviderServer
	p *Provider
}

// internalSchemaer is the optional bridge from a Resource back to the
// internal Schema struct (with Computed/ForceNew metadata). Phase-2
// resources implement it so Plan can mark unknowns and detect ForceNew.
// Resources that don't implement it get a degenerate plan: proposed state
// passes through unchanged, no replace detection.
type internalSchemaer interface {
	internalSchema() Schema
}

// GetMetadata advertises supported resource types without forcing the
// client to fetch full schemas.
func (s *server) GetMetadata(_ context.Context, _ *tfplugin6.GetMetadata_Request) (*tfplugin6.GetMetadata_Response, error) {
	resources := make([]*tfplugin6.GetMetadata_ResourceMetadata, 0, len(s.p.Resources))
	for name := range s.p.Resources {
		resources = append(resources, &tfplugin6.GetMetadata_ResourceMetadata{TypeName: name})
	}
	return &tfplugin6.GetMetadata_Response{
		ServerCapabilities: &tfplugin6.ServerCapabilities{},
		Resources:          resources,
	}, nil
}

func (s *server) GetProviderSchema(_ context.Context, _ *tfplugin6.GetProviderSchema_Request) (*tfplugin6.GetProviderSchema_Response, error) {
	resourceSchemas := make(map[string]*tfplugin6.Schema, len(s.p.Resources))
	for name, r := range s.p.Resources {
		resourceSchemas[name] = r.Schema()
	}
	return &tfplugin6.GetProviderSchema_Response{
		Provider:           ProviderSchema.ToProto(),
		ResourceSchemas:    resourceSchemas,
		DataSourceSchemas:  map[string]*tfplugin6.Schema{},
		Functions:          map[string]*tfplugin6.Function{},
		ServerCapabilities: &tfplugin6.ServerCapabilities{},
	}, nil
}

func (s *server) ValidateProviderConfig(_ context.Context, _ *tfplugin6.ValidateProviderConfig_Request) (*tfplugin6.ValidateProviderConfig_Response, error) {
	return &tfplugin6.ValidateProviderConfig_Response{}, nil
}

func (s *server) ConfigureProvider(ctx context.Context, req *tfplugin6.ConfigureProvider_Request) (*tfplugin6.ConfigureProvider_Response, error) {
	cfg, err := Decode(req.Config, ProviderSchema.ImpliedType())
	if err != nil {
		return &tfplugin6.ConfigureProvider_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode provider config", err.Error())}}, nil
	}
	token := optString(cfg, "token")
	guildID := optString(cfg, "guild_id")
	if err := s.p.Configure(ctx, token, guildID); err != nil {
		return &tfplugin6.ConfigureProvider_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("configure provider", err.Error())}}, nil
	}
	return &tfplugin6.ConfigureProvider_Response{}, nil
}

func (s *server) ValidateResourceConfig(_ context.Context, req *tfplugin6.ValidateResourceConfig_Request) (*tfplugin6.ValidateResourceConfig_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.ValidateResourceConfig_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	ty := resourceImpliedType(r)
	if _, err := Decode(req.Config, ty); err != nil {
		return &tfplugin6.ValidateResourceConfig_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode resource config", err.Error())}}, nil
	}
	return &tfplugin6.ValidateResourceConfig_Response{}, nil
}

func (s *server) UpgradeResourceState(_ context.Context, req *tfplugin6.UpgradeResourceState_Request) (*tfplugin6.UpgradeResourceState_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.UpgradeResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	ty := resourceImpliedType(r)
	if req.RawState == nil || len(req.RawState.Json) == 0 {
		dv, err := nilEncoded(ty)
		if err != nil {
			return &tfplugin6.UpgradeResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode null state", err.Error())}}, nil
		}
		return &tfplugin6.UpgradeResourceState_Response{UpgradedState: dv}, nil
	}
	val, err := ctyjson.Unmarshal(req.RawState.Json, ty)
	if err != nil {
		return &tfplugin6.UpgradeResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unmarshal raw state", err.Error())}}, nil
	}
	dv, err := Encode(val, ty)
	if err != nil {
		return &tfplugin6.UpgradeResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode upgraded state", err.Error())}}, nil
	}
	return &tfplugin6.UpgradeResourceState_Response{UpgradedState: dv}, nil
}

func (s *server) ReadResource(ctx context.Context, req *tfplugin6.ReadResource_Request) (*tfplugin6.ReadResource_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.ReadResource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	ty := resourceImpliedType(r)
	state, err := Decode(req.CurrentState, ty)
	if err != nil {
		return &tfplugin6.ReadResource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode current state", err.Error())}}, nil
	}
	id := r.IDFromState(state)
	got, err := r.Read(ctx, id)
	if err != nil {
		return &tfplugin6.ReadResource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("read resource", err.Error())}}, nil
	}
	if got == cty.NilVal {
		dv, err := nilEncoded(ty)
		if err != nil {
			return &tfplugin6.ReadResource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode null state", err.Error())}}, nil
		}
		return &tfplugin6.ReadResource_Response{NewState: dv}, nil
	}
	dv, err := Encode(got, ty)
	if err != nil {
		return &tfplugin6.ReadResource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode new state", err.Error())}}, nil
	}
	return &tfplugin6.ReadResource_Response{NewState: dv}, nil
}

func (s *server) PlanResourceChange(_ context.Context, req *tfplugin6.PlanResourceChange_Request) (*tfplugin6.PlanResourceChange_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	ty := resourceImpliedType(r)

	prior, err := Decode(req.PriorState, ty)
	if err != nil {
		return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode prior", err.Error())}}, nil
	}
	proposed, err := Decode(req.ProposedNewState, ty)
	if err != nil {
		return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode proposed", err.Error())}}, nil
	}
	config, err := Decode(req.Config, ty)
	if err != nil {
		return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode config", err.Error())}}, nil
	}

	priorNull := prior == cty.NilVal || prior.IsNull()
	proposedNull := proposed == cty.NilVal || proposed.IsNull()

	// Resources that opt into PlanModifier override default logic entirely.
	if pm, ok := r.(PlanModifier); ok {
		planned, err := pm.PlanChange(prior, config, proposed)
		if err != nil {
			return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("plan change", err.Error())}}, nil
		}
		dv, err := Encode(planned, ty)
		if err != nil {
			return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode planned", err.Error())}}, nil
		}
		return &tfplugin6.PlanResourceChange_Response{PlannedState: dv}, nil
	}

	// Delete: proposed null wins regardless of prior.
	if proposedNull {
		dv, err := nilEncoded(ty)
		if err != nil {
			return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode null planned", err.Error())}}, nil
		}
		return &tfplugin6.PlanResourceChange_Response{PlannedState: dv}, nil
	}

	sch, hasSchema := internalSchemaOf(r)
	planned := proposed

	if hasSchema {
		attrs := proposed.AsValueMap()
		if attrs == nil {
			attrs = map[string]cty.Value{}
		}
		var configAttrs map[string]cty.Value
		if !(config == cty.NilVal || config.IsNull()) {
			configAttrs = config.AsValueMap()
		}
		var priorAttrs map[string]cty.Value
		if !priorNull {
			priorAttrs = prior.AsValueMap()
		}
		for _, a := range sch.Block.Attributes {
			if !a.Computed {
				continue
			}
			cfgVal, hasCfg := cty.NilVal, false
			if configAttrs != nil {
				cfgVal, hasCfg = configAttrs[a.Name]
			}
			userSet := hasCfg && !cfgVal.IsNull()
			if userSet {
				continue
			}
			if priorNull {
				// Create: computed but not set → unknown until apply.
				attrs[a.Name] = cty.UnknownVal(a.Type)
				continue
			}
			// Update: preserve prior computed value if present, else unknown.
			if pv, ok := priorAttrs[a.Name]; ok && !pv.IsNull() {
				attrs[a.Name] = pv
			} else {
				attrs[a.Name] = cty.UnknownVal(a.Type)
			}
		}
		planned = cty.ObjectVal(attrs)
	}

	var requiresReplace []*tfplugin6.AttributePath
	if hasSchema && !priorNull && !(config == cty.NilVal || config.IsNull()) {
		priorAttrs := prior.AsValueMap()
		configAttrs := config.AsValueMap()
		for _, a := range sch.Block.Attributes {
			if !a.ForceNew {
				continue
			}
			pv, pok := priorAttrs[a.Name]
			cv, cok := configAttrs[a.Name]
			if !pok || !cok {
				continue
			}
			if !pv.RawEquals(cv) {
				requiresReplace = append(requiresReplace, attrPath(a.Name))
			}
		}
	}

	dv, err := Encode(planned, ty)
	if err != nil {
		return &tfplugin6.PlanResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode planned", err.Error())}}, nil
	}
	return &tfplugin6.PlanResourceChange_Response{
		PlannedState:    dv,
		RequiresReplace: requiresReplace,
	}, nil
}

func (s *server) ApplyResourceChange(ctx context.Context, req *tfplugin6.ApplyResourceChange_Request) (*tfplugin6.ApplyResourceChange_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	ty := resourceImpliedType(r)
	prior, err := Decode(req.PriorState, ty)
	if err != nil {
		return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode prior", err.Error())}}, nil
	}
	planned, err := Decode(req.PlannedState, ty)
	if err != nil {
		return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("decode planned", err.Error())}}, nil
	}

	priorNull := prior == cty.NilVal || prior.IsNull()
	plannedNull := planned == cty.NilVal || planned.IsNull()

	switch {
	case priorNull && plannedNull:
		dv, err := nilEncoded(ty)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode null", err.Error())}}, nil
		}
		return &tfplugin6.ApplyResourceChange_Response{NewState: dv}, nil
	case priorNull:
		out, err := r.Create(ctx, planned)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("create", err.Error())}}, nil
		}
		dv, err := Encode(out, ty)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode created", err.Error())}}, nil
		}
		return &tfplugin6.ApplyResourceChange_Response{NewState: dv}, nil
	case plannedNull:
		if err := r.Delete(ctx, prior); err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("delete", err.Error())}}, nil
		}
		dv, err := nilEncoded(ty)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode null", err.Error())}}, nil
		}
		return &tfplugin6.ApplyResourceChange_Response{NewState: dv}, nil
	default:
		out, err := r.Update(ctx, prior, planned)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("update", err.Error())}}, nil
		}
		dv, err := Encode(out, ty)
		if err != nil {
			return &tfplugin6.ApplyResourceChange_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode updated", err.Error())}}, nil
		}
		return &tfplugin6.ApplyResourceChange_Response{NewState: dv}, nil
	}
}

func (s *server) ImportResourceState(ctx context.Context, req *tfplugin6.ImportResourceState_Request) (*tfplugin6.ImportResourceState_Response, error) {
	r, ok := s.p.Resources[req.TypeName]
	if !ok {
		return &tfplugin6.ImportResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("unknown resource type", req.TypeName)}}, nil
	}
	imp, ok := r.(ImportableResource)
	if !ok {
		return &tfplugin6.ImportResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("import not supported", fmt.Sprintf("resource type %q does not support import", req.TypeName))}}, nil
	}
	val, err := imp.Import(ctx, req.Id)
	if err != nil {
		return &tfplugin6.ImportResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("import", err.Error())}}, nil
	}
	dv, err := Encode(val, resourceImpliedType(r))
	if err != nil {
		return &tfplugin6.ImportResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("encode imported", err.Error())}}, nil
	}
	return &tfplugin6.ImportResourceState_Response{
		ImportedResources: []*tfplugin6.ImportResourceState_ImportedResource{{TypeName: req.TypeName, State: dv}},
	}, nil
}

func (s *server) MoveResourceState(_ context.Context, _ *tfplugin6.MoveResourceState_Request) (*tfplugin6.MoveResourceState_Response, error) {
	return &tfplugin6.MoveResourceState_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("move not supported", "discform does not implement MoveResourceState")}}, nil
}

func (s *server) ValidateDataResourceConfig(_ context.Context, _ *tfplugin6.ValidateDataResourceConfig_Request) (*tfplugin6.ValidateDataResourceConfig_Response, error) {
	return &tfplugin6.ValidateDataResourceConfig_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("no data sources", "discform does not expose any data sources")}}, nil
}

func (s *server) ReadDataSource(_ context.Context, _ *tfplugin6.ReadDataSource_Request) (*tfplugin6.ReadDataSource_Response, error) {
	return &tfplugin6.ReadDataSource_Response{Diagnostics: []*tfplugin6.Diagnostic{errorDiag("no data sources", "discform does not expose any data sources")}}, nil
}

func (s *server) GetFunctions(_ context.Context, _ *tfplugin6.GetFunctions_Request) (*tfplugin6.GetFunctions_Response, error) {
	return &tfplugin6.GetFunctions_Response{Functions: map[string]*tfplugin6.Function{}}, nil
}

func (s *server) CallFunction(_ context.Context, _ *tfplugin6.CallFunction_Request) (*tfplugin6.CallFunction_Response, error) {
	return &tfplugin6.CallFunction_Response{Error: &tfplugin6.FunctionError{Text: "discform exposes no functions"}}, nil
}

func (s *server) StopProvider(_ context.Context, _ *tfplugin6.StopProvider_Request) (*tfplugin6.StopProvider_Response, error) {
	return &tfplugin6.StopProvider_Response{}, nil
}

// helpers

func errorDiag(summary, detail string) *tfplugin6.Diagnostic {
	return &tfplugin6.Diagnostic{Severity: tfplugin6.Diagnostic_ERROR, Summary: summary, Detail: detail}
}

func nilEncoded(ty cty.Type) (*tfplugin6.DynamicValue, error) {
	return Encode(cty.NullVal(ty), ty)
}

func attrPath(name string) *tfplugin6.AttributePath {
	return &tfplugin6.AttributePath{Steps: []*tfplugin6.AttributePath_Step{{Selector: &tfplugin6.AttributePath_Step_AttributeName{AttributeName: name}}}}
}

// resourceImpliedType resolves the cty.Type for a resource. Prefers the
// internal Schema (richer metadata) when the resource exposes it; otherwise
// derives from the proto schema via per-resource convention. Phase-2
// resources will always implement internalSchemaer.
func resourceImpliedType(r Resource) cty.Type {
	if sch, ok := internalSchemaOf(r); ok {
		return sch.ImpliedType()
	}
	// Fallback: empty object — Decode will fail loudly if it's wrong.
	return cty.EmptyObject
}

func internalSchemaOf(r Resource) (Schema, bool) {
	if is, ok := r.(internalSchemaer); ok {
		return is.internalSchema(), true
	}
	return Schema{}, false
}

func optString(v cty.Value, name string) string {
	if v == cty.NilVal || v.IsNull() {
		return ""
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

