test-for-publish:
	go clean -testcache
	@go test ./... -coverpkg=./map_validator -coverprofile=cover.out && go tool cover -html=cover.out

tests-silent:
	go clean -testcache
	@go test ./...

tests:
	go clean -testcache
	go test -v ./...
