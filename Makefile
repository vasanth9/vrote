PREFIX ?= $(HOME)/.local/bin
BIN    := vrote
ALIAS  := vr

.PHONY: build install update test uninstall

build:
	go build -o $(BIN) .

install: build
	@mkdir -p $(PREFIX)
	@ln -sf "$(CURDIR)/$(BIN)" "$(PREFIX)/$(BIN)"
	@ln -sf "$(CURDIR)/$(BIN)" "$(PREFIX)/$(ALIAS)"
	@echo "Installed:"
	@echo "  $(PREFIX)/$(BIN) -> $(CURDIR)/$(BIN)"
	@echo "  $(PREFIX)/$(ALIAS) -> $(CURDIR)/$(BIN)"
	@"$(PREFIX)/$(BIN)" version

update:
	git pull --ff-only
	$(MAKE) test
	$(MAKE) install

test:
	go test -timeout 90s ./...

uninstall:
	rm -f "$(PREFIX)/$(BIN)" "$(PREFIX)/$(ALIAS)"
	@echo "Removed $(PREFIX)/$(BIN) and $(PREFIX)/$(ALIAS)"
