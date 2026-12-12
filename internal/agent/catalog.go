package agent

import (
	"context"
	"errors"
	"slices"
)

// Settings is a per-turn patch. An empty field leaves the provider in control.
type Settings struct {
	Model, Effort string
	Permission    Permission
}

type Permission string

const (
	PermissionAsk         Permission = "ask"
	PermissionPlan        Permission = "plan"
	PermissionReview      Permission = "review"
	PermissionFull        Permission = "full"
	PermissionAcceptEdits Permission = "accept-edits"
	PermissionPlanFirst   Permission = "plan-first"
)

// CatalogDriver queries provider metadata without creating a chat session.
type CatalogDriver interface {
	ReadCatalog(context.Context, Config) (Catalog, error)
}

type Effort struct{ ID, Label string }
type Command struct {
	Name, Description, Hint string
	skillPath               string
}
type Model struct {
	ID, Label, DefaultEffort string
	Efforts                  []Effort
}
type Catalog struct {
	Current  Settings
	Models   []Model
	Commands []Command
	// Non-nil when the session narrows the provider's supported modes.
	Permissions    []Permission
	PermissionHint string
}

// ConfigurableSession extends Session without changing existing drivers or callers.
type ConfigurableSession interface {
	Session
	PromptWithSettings(context.Context, string, Settings, Sink) error
}

func (c Catalog) snapshot() *Catalog {
	c.Commands = slices.Clone(c.Commands)
	c.Permissions = slices.Clone(c.Permissions)
	c.Models = slices.Clone(c.Models)
	for i := range c.Models {
		c.Models[i].Efforts = slices.Clone(c.Models[i].Efforts)
	}
	return &c
}

func (c Catalog) model(id string) (Model, bool) {
	for _, model := range c.Models {
		if model.ID == id {
			return model, true
		}
	}
	return Model{}, false
}

var errModel = errors.New("会话未提供所选模型")
var errEffort = errors.New("所选模型未提供此推理强度")

func (m Model) supports(effort string) bool {
	return slices.ContainsFunc(m.Efforts, func(e Effort) bool { return e.ID == effort })
}
