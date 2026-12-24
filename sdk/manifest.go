// Package sdk describes version 1 native extension contributions.
package sdk

import "encoding/json"

type Manifest struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Engine      string        `json:"engine"`
	Entry       string        `json:"entry"`
	Permissions []string      `json:"permissions"`
	Contributes Contributions `json:"contributes"`
}
type Contributions struct {
	ObjectTypes   []ObjectType   `json:"objectTypes"`
	Commands      []Command      `json:"commands"`
	Keybindings   []Binding      `json:"keybindings"`
	Panels        []Panel        `json:"views"`
	Policies      []Policy       `json:"lodPolicies"`
	Presets       []Preset       `json:"creationPresets"`
	Renderers     []Renderer     `json:"renderers"`
	MenuEntries   []MenuEntry    `json:"menuEntries"`
	MenuProviders []MenuProvider `json:"menuProviders"`
	Menus         []MenuMount    `json:"menus"`
}
type MenuEntry struct {
	ID, Title, Icon, Command, Dynamic, When string
	Args                                    map[string]string
}
type MenuProvider struct {
	ID    string
	Items []MenuEntry
}
type MenuMount struct {
	ID, Menu, Entry, Before, After string
	Slot                           *int
}
type ObjectType struct {
	ID, Parent, Renderer string
	Version              int
	Schema               map[string]string
	Defaults             map[string]json.RawMessage
	Capabilities         []string
}
type Binding struct{ ID, Key, Command, When string }
type Panel struct {
	ID, Title, Command string
	Fields             []Field
}
type Field struct {
	ID, Label, Type, Value string
	Options                []string
}
type Command struct{ ID, Title, Export, When string }
type Policy struct {
	ID, Title  string
	Thresholds []float64
}
type Renderer struct {
	ID, Fill, Stroke, TextKey string
	Radius                    float64
}
type Preset struct {
	ID, Title, Type string
	Edit            bool
	Relation        bool
	Properties      map[string]json.RawMessage
}
type LayoutPlan struct {
	Spacing   float64               `json:"spacing,omitempty"`
	Positions map[string][2]float64 `json:"positions,omitempty"`
}
type Message struct {
	Type    string          `json:"type"`
	Version int             `json:"version"`
	Payload json.RawMessage `json:"payload"`
}
