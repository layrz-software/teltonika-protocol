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
.PHONY: wiki-fetch
wiki-fetch: ## Download the Teltonika wiki parameter pages into tools/avlgen/wiki
	cd tools/avlgen && go run . fetch -out wiki

.PHONY: wiki-fetch-html
wiki-fetch-html: ## Download the rendered (template-expanded) parameter pages into tools/avlgen/wiki-html
	cd tools/avlgen && go run . fetch -source view -out wiki-html

.PHONY: wiki-parse
wiki-parse: ## Parse tools/avlgen/wiki-html into the committed tools/avlgen/spec
	cd tools/avlgen && go run . parse -in wiki-html -out spec

.PHONY: generate
generate: ## Regenerate the Model enum, the Param enum and the conversion tables from tools/avlgen/spec
	go generate ./...
