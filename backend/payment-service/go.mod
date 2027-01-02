module tembus/payment-service

go 1.26.10

require (
	github.com/getsentry/sentry-go v0.48.0 // indirect
	github.com/google/uuid v1.6.0
	github.com/joho/godotenv v1.5.1
	github.com/lib/pq v1.12.3
	github.com/swaggo/http-swagger v1.3.4
)

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2 // indirect
	github.com/KyleBanks/depth v1.2.1 // indirect
	github.com/go-openapi/jsonpointer v1.0.0 // indirect
	github.com/go-openapi/jsonreference v1.0.0 // indirect
	github.com/go-openapi/spec v0.22.9 // indirect
	github.com/go-openapi/swag/conv v0.28.0 // indirect
	github.com/go-openapi/swag/jsonutils v0.28.0 // indirect
	github.com/go-openapi/swag/loading v0.28.0 // indirect
	github.com/go-openapi/swag/pools v0.28.0 // indirect
	github.com/go-openapi/swag/stringutils v0.28.0 // indirect
	github.com/go-openapi/swag/typeutils v0.28.0 // indirect
	github.com/go-openapi/swag/yamlutils v0.28.0 // indirect
	github.com/swaggo/files v1.0.1 // indirect
	github.com/swaggo/swag v1.16.6 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
)

require (
	tembus/pkg/actors v0.0.0
	tembus/pkg/logger v0.0.0
	tembus/pkg/resilience v0.0.0
	tembus/pkg/sentry v0.0.0
)

replace tembus/pkg/actors => ../pkg/actors

replace tembus/pkg/logger => ../pkg/logger

replace tembus/pkg/resilience => ../pkg/resilience

replace tembus/pkg/sentry => ../pkg/sentry
