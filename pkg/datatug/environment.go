package datatug

import (
	"fmt"
)

var _ IProjectItems[*Environment] = (Environments)(nil)

// Environments is a slice of pointers to Environment
type Environments ProjectItems[*Environment]

// Validate returns error if failed
func (v Environments) Validate() error {
	for i, env := range v {
		if err := env.Validate(); err != nil {
			return fmt.Errorf("validation failed for environment at index=%v, id=%v: %w", i, env.ID, err)
		}
	}
	return nil
}

func (v Environments) GetByID(id string) *Environment {
	return ProjectItems[*Environment](v).GetByID(id)
}

func (v Environments) IDs() []string {
	return ProjectItems[*Environment](v).IDs()
}

// Environment holds information about environment
type Environment struct {
	ProjectItem
	DbServers          EnvDbServers `json:"dbServers"`
	EditionConnections []string     `json:"editionConnections,omitempty"`
	// Kind is the environment kind (production, test, …), an independent
	// dimension from the environment's id and from tenants. Empty = unknown.
	Kind EnvironmentKind `json:"kind,omitempty"`
	// Retained only for JSON round trips; never read as execution or access configuration.
	jsonMetadata map[string]any
}

// Validate returns error if failed
func (v Environment) Validate() error {
	if err := v.ValidateWithOptions(false); err != nil {
		return err
	}
	if err := v.DbServers.Validate(); err != nil {
		return err
	}
	if err := uniqueConnectionIDs(v.EditionConnections); err != nil {
		return err
	}
	return v.Kind.Validate()
}

// ProjEnvBrief is one entry of the project file's "environments" summary: the
// environment's id and, when set, its title. Stores rebuild the summary from
// the environments folder on every write (see EnvironmentsSummary).
type ProjEnvBrief struct {
	ID    string `json:"id" firestore:"id"`
	Title string `json:"title,omitempty" firestore:"title,omitempty"`
	//NumberOf ProjEnvNumbers `json:"numberOf"` Lets not to have this for now as makes git conflicts resolution harder.
}

// ProjDbModelBrief hold env brief in project summary
type ProjDbModelBrief struct {
	ProjectItem
	NumberOf ProjDbModelNumbers `json:"numberOf"`
}

// ProjDbModelNumbers holds numbers for a dbmodel
type ProjDbModelNumbers struct {
	Schemas int `json:"schemas"`
	Tables  int `json:"tables"`
	Views   int `json:"views"`
}

// ProjEnvNumbers hold some numbers for environment
type ProjEnvNumbers struct {
	DbServers int `json:"dbServer"`
	Databases int `json:"databases"`
}
