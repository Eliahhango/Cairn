.PHONY: build test test-db run web

build:
	go build -o cairn ./cmd/cairn

test:
	go test ./config ./security ./scaffold ./audit ./provider -count=1

test-db:
	@test -n "$$CAIRN_TEST_DSN" || (echo "set CAIRN_TEST_DSN to a disposable cairn_test_* database" && exit 1)
	go test ./... -count=1

run: build
	./cairn

web:
	cd web && NEXT_EXPORT=1 next build --webpack && rm -rf ../webui/dist && cp -R out ../webui/dist
