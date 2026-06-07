BINDIR := bin

.PHONY: all build clean report smoke

all: build

build:
	go build -o $(BINDIR)/bench-speed   ./scripts/bench-speed
	go build -o $(BINDIR)/bench-quality ./scripts/bench-quality
	go build -o $(BINDIR)/bench-domain  ./scripts/bench-domain
	go build -o $(BINDIR)/report        ./scripts/report

report: build
	./$(BINDIR)/report

clean:
	rm -rf $(BINDIR)

# Quick smoke test: ollama must be running
smoke:
	./$(BINDIR)/bench-speed  -provider ollama -model $(MODEL) -runs 1
	./$(BINDIR)/bench-quality -provider ollama -model $(MODEL)
	./$(BINDIR)/bench-domain  -provider ollama -model $(MODEL) -config prompts/domain.example.json
