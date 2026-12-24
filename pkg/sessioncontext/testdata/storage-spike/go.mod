module github.com/datatug/datatug-core/pkg/sessioncontext/testdata/storage-spike

go 1.27.0

require (
	github.com/dal-go/dalgo v0.105.5
	github.com/dal-go/record v0.1.6-0.20261201094123-a7001b3b931a
	github.com/datatug/datatug-core v0.146.13
	github.com/openvaultdb/openvaultdb-go v0.26.5
	modernc.org/sqlite v1.64.0
)

require (
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.22.0 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.2.8 // indirect
	cloud.google.com/go/compute/metadata v0.9.0 // indirect
	cloud.google.com/go/firestore v1.24.0 // indirect
	cloud.google.com/go/longrunning v1.2.0 // indirect
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/RoaringBitmap/roaring/v2 v2.34.0 // indirect
	github.com/bits-and-blooms/bitset v1.29.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dal-go/dalgo2firestore v0.10.3 // indirect
	github.com/dal-go/dalgo2http v0.4.0 // indirect
	github.com/dal-go/dalgo2mysql v0.2.2 // indirect
	github.com/dal-go/dalgo2postgres v0.9.4 // indirect
	github.com/dal-go/dalgo2sql v0.29.7 // indirect
	github.com/dal-go/dalgo2sqlite v0.4.7 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/georgysavva/scany/v2 v2.1.4 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-sql-driver/mysql v1.10.0 // indirect
	github.com/gofrs/flock v0.13.2 // indirect
	github.com/google/go-github/v88 v88.0.0 // indirect
	github.com/google/go-querystring v1.2.0 // indirect
	github.com/google/s2a-go v0.1.9 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.20 // indirect
	github.com/googleapis/gax-go/v2 v2.23.0 // indirect
	github.com/ingitdb/dalgo2ingitdb v0.7.3 // indirect
	github.com/ingitdb/dalgo2ingitdb4github v0.2.3 // indirect
	github.com/ingitdb/ingitdb-go/ingitdb v0.11.5 // indirect
	github.com/ingr-io/ingr-go v0.0.2 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.10.0 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mschoch/smat v0.2.0 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/qri-io/jsonpointer v0.1.1 // indirect
	github.com/qri-io/jsonschema v0.2.1 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/strongo/random v0.0.3 // indirect
	github.com/strongo/slice v0.3.18 // indirect
	github.com/strongo/validation v0.0.21 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.70.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.70.0 // indirect
	go.opentelemetry.io/otel v1.45.0 // indirect
	go.opentelemetry.io/otel/metric v1.45.0 // indirect
	go.opentelemetry.io/otel/trace v1.45.0 // indirect
	go.starlark.net v0.0.0-20261021141710-4f4267fb140d // indirect
	golang.org/x/crypto v0.54.0 // indirect
	golang.org/x/net v0.57.0 // indirect
	golang.org/x/oauth2 v0.36.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	google.golang.org/api v0.292.0 // indirect
	google.golang.org/genproto v0.0.0-20260803160001-6ac0973c030d // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20260803160001-6ac0973c030d // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260803160001-6ac0973c030d // indirect
	google.golang.org/grpc v1.83.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/datatug/datatug-core => ../../../../

// openvaultdb-go v0.25.6 imports github.com/dal-go/dalgo/dtql, which DALgo
// renamed to tugql in v0.95.2. The require above still records the build
// list's minimum (v0.95.2, selected by datatug-core); this pin keeps the
// fixture on the pre-rename DALgo API OVDB v0.25.6 actually compiles against.
// Drop it when this fixture moves to an OVDB Go release built on tugql.
replace github.com/dal-go/dalgo => github.com/dal-go/dalgo v0.105.5
