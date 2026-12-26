BIN := bin/terminal-clock
EXT_UUID := terminal-clock@local
EXT_SRC := extension/$(EXT_UUID)
EXT_DEST := $(HOME)/.local/share/gnome-shell/extensions/$(EXT_UUID)

.PHONY: build test vet install-extension uninstall-extension

build:
	@mkdir -p bin
	go build -o $(BIN) ./cmd/terminal-clock

test:
	go test ./...

vet:
	go vet ./...

install-extension:
	@mkdir -p $(dir $(EXT_DEST))
	rm -rf $(EXT_DEST)
	cp -r $(EXT_SRC) $(EXT_DEST)
	@echo "Installed extension to $(EXT_DEST)"
	@echo "Next steps:"
	@echo "  1. Log out and back in once so GNOME Shell discovers the new extension (required on GNOME Wayland)."
	@echo "  2. gnome-extensions enable $(EXT_UUID)"

uninstall-extension:
	-gnome-extensions disable $(EXT_UUID) 2>/dev/null || true
	rm -rf $(EXT_DEST)
