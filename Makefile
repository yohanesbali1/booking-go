ifneq (,$(wildcard .env))
include .env
export
endif

DATABASE_URL ?= postgres://root:password@localhost:5432/antrian?sslmode=disable
DB_URL ?= $(DATABASE_URL)

MIGRATE_VERSION := v4.17.1

.PHONY: run migrate-create migrate-up migrate-down migrate-force seeder db-check

# Run application
run:
	go run ./cmd/api

# Check database connection
db-check:
	psql "$(DB_URL)" -c "SELECT current_database(), current_user, version();"

# Create migration
migrate-create:
	@test -n "$(name)" || (echo "Contoh: make migrate-create name=create_tickets"; exit 1)
	migrate create -ext sql -dir migrations -seq $(name)

# Run migrations
migrate-up:
	migrate -path migrations -database "$(DB_URL)" up

# Rollback one migration
migrate-down:
	migrate -path migrations -database "$(DB_URL)" down 1

# Force migration version (use when migration is dirty)
migrate-force:
	@test -n "$(version)" || (echo "Contoh: make migrate-force version=3"; exit 1)
	migrate -path migrations -database "$(DB_URL)" force $(version)

# Seeder
seeder:
	@mkdir -p seeders
	@from="$(from)"; to="$(to)"; \
	if [ -n "$(range)" ]; then from=$${range%-*}; to=$${range#*-}; fi; \
	files=""; \
	for f in $$(ls -1 seeders/*.sql 2>/dev/null | sort); do \
		[ -e "$$f" ] || continue; \
		base=$$(basename "$$f" .sql); \
		num=$$(echo "$$base" | sed -E 's/^0*([0-9]+).*/\1/'); \
		echo "$$num" | grep -qE '^[0-9]+$$' || num=""; \
		if [ -n "$(name)" ]; then \
			echo "$$base" | grep -q "$(name)" && files="$$files $$f"; \
			continue; \
		fi; \
		if [ -n "$(only)" ]; then \
			[ "$$num" = "$(only)" ] && files="$$files $$f"; \
			continue; \
		fi; \
		if [ -n "$$from" ] && [ -n "$$num" ] && [ "$$num" -lt "$$from" ]; then continue; fi; \
		if [ -n "$$to" ] && [ -n "$$num" ] && [ "$$num" -gt "$$to" ]; then continue; fi; \
		files="$$files $$f"; \
	done; \
	if [ -z "$$files" ]; then echo "Seeder tidak ditemukan"; exit 1; fi; \
	for f in $$files; do \
		echo "==> Menjalankan $$f"; \
		psql "$(DB_URL)" -v ON_ERROR_STOP=1 -f "$$f" || exit 1; \
	done

