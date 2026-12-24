// Samples for "make lint-test". The nested module keeps them out of the
// build. pgx, River and Prometheus are empty stand-ins with made-up versions, so nothing
// is downloaded and no scanner reports them.
module github.com/sonphfs/excubitorhq

go 1.26

require (
	github.com/jackc/pgx/v5 v5.999.0
	github.com/prometheus/client_golang v1.999.0
	github.com/riverqueue/river v0.999.0
)

replace (
	github.com/jackc/pgx/v5 => ./stubs/pgx
	github.com/prometheus/client_golang => ./stubs/prometheus
	github.com/riverqueue/river => ./stubs/river
)
