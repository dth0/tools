export CGO_ENABLED := 0

BINDIR ?= $(HOME)/.local/bin

# Every directory under cmd/ is a tool; adding one needs no changes here.
TOOLS := $(notdir $(patsubst %/,%,$(wildcard cmd/*/)))

.PHONY: build install uninstall test vet clean \
	$(TOOLS) $(addprefix install-,$(TOOLS)) $(addprefix uninstall-,$(TOOLS))

build: $(TOOLS)

$(TOOLS):
	go build -o bin/$@ ./cmd/$@

install: $(addprefix install-,$(TOOLS))

$(addprefix install-,$(TOOLS)): install-%:
	@mkdir -p "$(BINDIR)"
	go build -o "$(BINDIR)/$*" ./cmd/$*

uninstall: $(addprefix uninstall-,$(TOOLS))

$(addprefix uninstall-,$(TOOLS)): uninstall-%:
	rm -f "$(BINDIR)/$*"

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
