package provider

// Schema definitions for the provider and its resources.
//
// Once tfplugin6 stubs are generated, schemas are returned from
// GetProviderSchema as tfplugin6.Schema values. Define them here
// as Go literals and convert in provider.go's GetProviderSchema impl.
//
// Sketch:
//
//   var ProviderSchema = Schema{
//       Attributes: []Attribute{
//           {Name: "token", Type: "string", Optional: true, Sensitive: true},
//       },
//   }
//
//   var TextChannelSchema = Schema{
//       Attributes: []Attribute{
//           {Name: "id",       Type: "string", Computed: true},
//           {Name: "guild_id", Type: "string", Required: true},
//           {Name: "name",     Type: "string", Required: true},
//           {Name: "topic",    Type: "string", Optional: true},
//           {Name: "position", Type: "number", Optional: true, Computed: true},
//       },
//   }

// Attribute describes a single schema field. Mirror tfplugin6.Schema_Attribute
// shape so conversion in provider.go is mechanical.
type Attribute struct {
	Name      string
	Type      string // "string" | "number" | "bool" | ...
	Required  bool
	Optional  bool
	Computed  bool
	Sensitive bool
}

type Schema struct {
	Attributes []Attribute
}
