.PHONY: test
test: ## Run the tests with the race detector
	go test -race ./...

.PHONY: cover
cover: ## Run the tests with coverage and fail below 90%
	go test -race -covermode=atomic -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tee coverage.txt
	@awk '/^total:/ { sub("%","",$$3); if ($$3+0 < 90) { print "coverage below 90%"; exit 1 } }' coverage.txt

.PHONY: lint
lint: ## Run golangci-lint
	golangci-lint run ./...

.PHONY: fuzz
fuzz: ## Fuzz Decode for 30 seconds
	go test -run='^$$' -fuzz=FuzzDecode -fuzztime=30s .

.PHONY: example
example:
	$(MAKE) -C example run