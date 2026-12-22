module tembus/developer-platform-service

go 1.26.10

require (
	github.com/golang-jwt/jwt/v5 v5.3.1
	github.com/google/uuid v1.6.0
	github.com/lib/pq v1.12.3
	golang.org/x/crypto v0.55.0
)

require (
	tembus/pkg/testdb v0.0.0
)

replace tembus/pkg/testdb => ../pkg/testdb
