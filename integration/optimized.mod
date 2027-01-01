module github.com/xue-ding-e/gorm-gen-typedscan/integration

go 1.23.0

require (
	github.com/xue-ding-e/gorm-gen-typedscan v0.0.0
	golang.org/x/tools v0.26.0
	gorm.io/driver/postgres v1.6.0
	gorm.io/gen v0.3.29
	gorm.io/gorm v1.31.2
	gorm.io/plugin/dbresolver v1.6.2
)

require (
	filippo.io/edwards25519 v1.1.0 // indirect
	github.com/go-sql-driver/mysql v1.8.1 // indirect
	github.com/google/uuid v1.3.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.6.0 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/jinzhu/inflection v1.0.0 // indirect
	github.com/jinzhu/now v1.1.5 // indirect
	golang.org/x/crypto v0.31.0 // indirect
	golang.org/x/exp v0.0.0-20240112132812-db7319d0e0e3 // indirect
	golang.org/x/mod v0.21.0 // indirect
	golang.org/x/sync v0.10.0 // indirect
	golang.org/x/text v0.21.0 // indirect
	gorm.io/datatypes v1.2.4 // indirect
	gorm.io/driver/mysql v1.5.7 // indirect
	gorm.io/hints v1.1.0 // indirect
)

replace github.com/xue-ding-e/gorm-gen-typedscan => ..

replace gorm.io/gen => github.com/xue-ding-e/gen v0.3.28-0.20270101181503-ca2166f66534
replace gorm.io/gorm => github.com/xue-ding-e/gorm v1.31.3-0.20261230214445-555c82d9a1a6
