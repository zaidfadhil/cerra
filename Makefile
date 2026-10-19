install:
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		echo "Running go get -u ./... in $$dir"; \
		( cd $$dir && go get -u ./... ); \
	done

tidy:
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		echo "Running go mod tidy in $$dir"; \
		( cd $$dir && go mod tidy ); \
	done

lint:
	golangci-lint run ./...

test:
	@echo "mode: atomic" > coverage.out
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		echo "Running tests in $$dir"; \
		( cd $$dir && go test -count=1 -v -cover -race -covermode=atomic -coverprofile=coverage.tmp ./... ); \
		tail -n +2 $$dir/coverage.tmp >> coverage.out; \
		rm $$dir/coverage.tmp; \
	done

release-tags:
	@if [ -z "$(VERSION)" ]; then \
		echo "make release-tags VERSION=v0.0.0"; \
		exit 1; \
	fi
	@echo "Creating git tags for all modules with version $(VERSION)"
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		if [ "$$dir" = "." ]; then \
			echo "Creating main module tag: $(VERSION)"; \
			git tag -a $(VERSION) -m "$(VERSION)"; \
		else \
			module_name=$$(basename $$dir); \
			echo "Creating $$module_name module tag: $$module_name/$(VERSION)"; \
			git tag -a $$module_name/$(VERSION) -m "$$module_name/$(VERSION)"; \
		fi \
	done
	@echo "to push all tags run: git push origin --tags"

release:
	@if [ -z "$(VERSION)" ]; then \
		echo "Usage: make release VERSION=v0.0.0"; \
		exit 1; \
	fi
	@echo "$(VERSION)" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$$' || (echo "Invalid VERSION '$(VERSION)' - expected vMAJOR.MINOR.PATCH (e.g. v0.1.8)"; exit 1)
	@if ! git diff --quiet || ! git diff --cached --quiet; then \
		echo "Working tree not clean - commit or stash changes first"; \
		git status --short; \
		exit 1; \
	fi
	@if git rev-parse "$(VERSION)" >/dev/null 2>&1; then echo "Tag $(VERSION) already exists"; exit 1; fi
	@for mod in amqp redis; do \
		if git rev-parse "$$mod/$(VERSION)" >/dev/null 2>&1; then echo "Tag $$mod/$(VERSION) already exists"; exit 1; fi; \
	done
	@echo "Bumping submodule go.mod cerra dependency to $(VERSION)..."
	@find . -name "go.mod" -exec grep -l "github.com/zaidfadhil/cerra v" {} \; 2>/dev/null | while read -r f; do \
		echo "  updating $$f"; \
		sed -i.bak "s|github.com/zaidfadhil/cerra v.*|github.com/zaidfadhil/cerra $(VERSION)|" "$$f" && rm -f "$$f.bak"; \
	done; \
	if [ -z "$$(find . -name "go.mod" -exec grep -l "github.com/zaidfadhil/cerra v" {} \; 2>/dev/null)" ]; then \
		echo "  no submodule go.mod requires bumping"; \
	fi
	@echo "Running go mod tidy..."
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		echo "  tidy $$dir"; \
		( cd "$$dir" && go mod tidy ); \
	done
	@if git diff --quiet && git diff --cached --quiet; then \
		echo "No version changes to commit (already at $(VERSION))"; \
	else \
		echo "Committing version bump to $(VERSION)..."; \
		git add -A -- $$(find . -name "go.mod") $$(find . -name "go.sum"); \
		git commit -m "bump versions to $(VERSION)"; \
	fi
	@echo "Creating git tags for $(VERSION)..."
	@find . -name "go.mod" -exec dirname {} \; | while read dir; do \
		if [ "$$dir" = "." ]; then \
			echo "  tag $(VERSION)"; \
			git tag -a $(VERSION) -m "$(VERSION)"; \
		else \
			module_name=$$(basename $$dir); \
			echo "  tag $$module_name/$(VERSION)"; \
			git tag -a $$module_name/$(VERSION) -m "$$module_name/$(VERSION)"; \
		fi \
	done
	@echo "Pushing commits and tags..."
	@branch=$$(git rev-parse --abbrev-ref HEAD); \
	git push origin "$$branch"; \
	git push origin --tags
	@echo "Release $(VERSION) done"
