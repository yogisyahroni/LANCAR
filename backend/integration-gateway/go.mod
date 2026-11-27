module tembus/integration-gateway

go 1.26.10

require (
	github.com/google/uuid v1.6.0
	github.com/joho/godotenv v1.5.1
	github.com/lib/pq v1.12.3
)

require tembus/pkg/resilience v0.0.0

replace tembus/pkg/resilience => ../pkg/resilience
