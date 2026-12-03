package storage

import (
	"fmt"
	"strings"
)

const (
	RepoRootDataTugFileName = ".datatug.yaml"
	BoardsFolder            = "boards"
	CardsFolder             = "cards"
	ProjectSummaryFileName  = "datatug-project.json"
	DataFolder              = "data"
	DbsFolder               = "dbs"
	EnvDbCatalogsFolder     = "catalogs"
	DbModelsFolder          = "dbmodels"
	EntitiesFolder          = "entities"
	EnvironmentsFolder      = "environments"
	QueriesFolder           = "queries"
	// PipesFolder holds the project's own OpenFlange pipes, `pipes/<id>/OPENFLANGE.md`
	// with the implementation files beside it.
	PipesFolder = "pipes"
	// PipelinesFolder holds the project's OpenFlange pipelines, `pipelines/<id>/pipeline.yaml`.
	PipelinesFolder  = "pipelines"
	RecordsetsFolder = "recordsets"
	ServersFolder    = "servers"
	SchemasFolder    = "schemas"
	//TablesFolder            = "tables"
	//ViewsFolder             = "views"
	//DatatugFolder          = "datatug"
)

func JsonFileName(id, suffix string) string {
	if suffix == "" {
		return id + ".json"
	}
	switch suffix {
	case
		BoardFileSuffix,
		CardFileSuffix,
		DbCatalogFileSuffix,
		DbCatalogObjectFileSuffix,
		DbCatalogRefsFileSuffix,
		DbModelFileSuffix,
		DbModelIndexesFileSuffix,
		DbServerFileSuffix,
		RecordsetFileSuffix,
		EntityFileSuffix,
		EnvFileSuffix,
		ServerFileSuffix,
		ColumnsFileSuffix,
		QueryFileSuffix:
		// OK
	default:
		panic(fmt.Sprintf("unknown JSON file suffix=[%v], id=[%v]", suffix, id))

	}
	return fmt.Sprintf("%v.%v.json", id, suffix)
}

func GetProjItemIDFromFileName(fileName string) (id string, suffix string) {
	parts := strings.Split(fileName, ".")
	if len(parts) < 3 {
		return "", ""
	}
	suffixIndex := len(parts) - 2
	suffix = parts[suffixIndex]
	id = strings.Join(parts[:suffixIndex], ".")
	return
}

const (
	BoardFileSuffix           = "board"
	CardFileSuffix            = "card"
	DbCatalogFileSuffix       = "db"
	DbCatalogObjectFileSuffix = "objects"
	DbCatalogRefsFileSuffix   = "refs"
	DbModelFileSuffix         = "dbmodel"
	// DbModelRefsFileSuffix is the suffix of the file that holds the foreign
	// keys of a DB model, "<id>.refs.json" (spec/features/model-foreign-keys-file).
	// It is the suffix JsonFileName already accepts for refs files.
	DbModelRefsFileSuffix = DbCatalogRefsFileSuffix
	// DbModelIndexesFileSuffix is the suffix of the file that holds the
	// indexes of a DB model, "<id>.indexes.json"
	// (spec/features/model-indexes-file).
	DbModelIndexesFileSuffix = "indexes"
	//DbSchemaFileSuffix        = "schema"
	DbServerFileSuffix  = "dbserver"
	RecordsetFileSuffix = "recordset"
	EntityFileSuffix    = "entity"
	// EnvFileSuffix is the suffix datatug-demo-projects and datatug-cli use
	// for an environment's own file: "<id>.env.json", one per environment
	// directory - the layout LoadEnvironment(s) must also accept alongside
	// the legacy EnvironmentSummaryFileName.
	EnvFileSuffix     = "env"
	ServerFileSuffix  = "server"
	ColumnsFileSuffix = "columns"
	QueryFileSuffix   = "query"
)

const (
	EnvironmentSummaryFileName = "environment-summary.json"
)
