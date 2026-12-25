.DEFAULT_GOAL := help
SHELL := /bin/sh
DC := docker compose -f compose.yaml
# Домен хранится в .env сервера и переживает обновление исходников.
export DOMAIN

.PHONY: help init up deploy status logs down migrate accounts backup config pack run build test
help:
	@echo 'make up                    Запустить Docker на 127.0.0.1:8090'
	@echo 'make deploy DOMAIN=...     Включить домен с HTTPS или обновить сайт'
	@echo 'make accounts              Показать стартовые логины и пароли'
	@echo 'make status / logs / down  Состояние, журнал, остановка без удаления данных'
	@echo 'make backup / migrate      Дамп PostgreSQL или обновление схемы'
	@echo 'make pack                  Архив проекта для загрузки на сервер'
	@echo 'make run / build / test    Разработка без Docker'

init:
	@if test ! -f .env; then \
		set -eu; umask 077; tmp=$$(mktemp .env.XXXXXX); trap 'rm -f "$$tmp"' EXIT; \
		printf 'DOMAIN=\nLOCAL_PORT=8090\n' > "$$tmp"; \
		for key in POSTGRES_PASSWORD APP_DB_PASSWORD INITIAL_ADMIN_PASSWORD INITIAL_MANAGER_PASSWORD INITIAL_CLIENT_PASSWORD INITIAL_GUEST_PASSWORD; do \
			pass=$$(openssl rand -hex 16); printf '%s=%s\n' "$$key" "$$pass" >> "$$tmp"; \
		done; \
		ln "$$tmp" .env; echo 'Создан .env. Сохрани этот файл на сервере.'; \
	fi

# Читаем DOMAIN из .env в Compose, даже если на машине есть одноимённая переменная.
up: init
	@set -e; unset DOMAIN; profile=''; \
	if grep -q '^DOMAIN=.' .env; then profile='--profile https'; fi; \
	$(DC) $$profile up -d --build --wait --wait-timeout 150

deploy: init
	@set -eu; \
	if [ -n "$$DOMAIN" ]; then \
		printf '%s\n' "$$DOMAIN" | grep -Eq '^([a-zA-Z0-9][a-zA-Z0-9-]*\.)+[a-zA-Z]{2,63}$$' || { echo 'Укажи домен без https:// и пути'; exit 1; }; \
		sed -i "s/^DOMAIN=.*/DOMAIN=$$DOMAIN/" .env; \
	fi; \
	grep -q '^DOMAIN=.' .env || { echo 'Пример: make deploy DOMAIN=fitness.example.org'; exit 1; }
	@$(MAKE) --no-print-directory up
	@echo "Адрес: https://$$(sed -n 's/^DOMAIN=//p' .env)"

status:
	@$(DC) --profile https ps
logs:
	@$(DC) --profile https logs --tail=80 -f
down:
	@$(DC) --profile https down

config: init
	@$(DC) --profile https config --quiet
migrate: init
	@$(DC) up -d --wait db
	@$(DC) run --rm --no-deps --build app migrate

accounts:
	@awk -F= '/^INITIAL_.*_PASSWORD=/{split($$1,name,"_"); print tolower(name[2]),$$2}' .env

backup:
	@set -eu; umask 077; mkdir -p backups; \
	file=backups/pulseup-$$(date -u +%Y%m%d-%H%M%S).dump; \
	trap 'rm -f "$$file.part"' EXIT; \
	$(DC) exec -T db pg_dump -U postgres -d pulseup -Fc > "$$file.part"; \
	test -s "$$file.part"; mv "$$file.part" "$$file"; echo "$$file"

pack:
	@tar --exclude='backend/internal/server/web/dist' --exclude='*.db*' --exclude='.env*' \
		-czf pulseup-server.tar.gz Makefile Dockerfile .dockerignore compose.yaml deploy \
		package.json package-lock.json vite.config.js frontend/src frontend/public frontend/index.html \
		backend/cmd backend/internal/server go.mod go.sum README.md
	@echo 'pulseup-server.tar.gz'

build:
	npm run build
	mkdir -p dist
	go build -trimpath -o dist/pulseup ./backend/cmd
run:
	npm run build
	go run ./backend/cmd
test:
	npm run build
	go test ./...
