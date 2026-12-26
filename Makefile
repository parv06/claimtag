# Build and test everything. Nothing here uploads anything.
#
#   make test       every test suite
#   make packages   every installable package, into dist/ and the plugin folders
#
# Build output is listed in .gitignore; `git clean -Xn` shows it.

.PHONY: all build test test-go test-extension test-vscode test-jetbrains packages

all: build

build:
	go build -o bin/ ./cmd/...

test: test-go test-extension test-vscode test-jetbrains

# The gofmt of the Go that builds this module (go.mod names it), not the one
# on PATH: an older gofmt lays out some tables differently.
test-go:
	@files=$$("$$(go env GOROOT)/bin/gofmt" -l cmd internal rules e2e); \
	if [ -n "$$files" ]; then echo "gofmt would change:"; echo "$$files"; exit 1; fi
	go vet ./...
	go test -race ./...
	go test -race -tags e2e ./e2e/

test-extension: build
	cd extension && npm ci && npm test

test-vscode: build
	cd editors/vscode && npm ci && npm test

test-jetbrains: build
	cd editors/jetbrains && ./gradlew test

# The .deb, the tarballs, the npm package, the Python wheels, the browser
# packages and the editor plugins.
packages:
	goreleaser release --snapshot --clean
	python3 packaging/build-packages.py $(or $(VERSION),0.1.0)
	cd extension && npm ci && npm run package
	cd editors/vscode && npm ci && npm run package
	cd editors/jetbrains && ./gradlew buildPlugin
	claude plugin validate plugins/claude-code
