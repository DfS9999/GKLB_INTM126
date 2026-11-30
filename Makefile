.PHONY: test-unit test-chaincode test-backend test-frontend up down status rebuild-app test-e2e test

CC_MOD := $(if $(wildcard chaincode/vendor),-mod=vendor,)
BE_MOD := $(if $(wildcard backend/vendor),-mod=vendor,)

test-chaincode:
	go -C chaincode test $(CC_MOD) -race -v ./...

test-backend:
	go -C backend test $(BE_MOD) -race -v ./...

test-frontend:
	PATH="$(CURDIR)/../.local/node/bin:$(PATH)" node --test frontend/src/helpers.test.js

test-unit: test-chaincode test-backend test-frontend

up:
	chmod +x network/network.sh scripts/e2e-test.sh
	./network/network.sh up

down:
	./network/network.sh down

rebuild-app:
	./network/network.sh rebuild-app

status:
	./network/network.sh status

test-e2e:
	./scripts/e2e-test.sh

test: test-unit test-e2e
