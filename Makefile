BINDIR := bin

# All models currently loaded in local Ollama instance
OLLAMA_MODELS := $(shell ollama list 2>/dev/null | tail -n +2 | awk '{print $$1}')

.PHONY: all build clean report bench-all bench-quality-all bench-speed-all smoke

all: build

build:
	go build -o $(BINDIR)/bench-speed   ./scripts/bench-speed
	go build -o $(BINDIR)/bench-quality ./scripts/bench-quality
	go build -o $(BINDIR)/bench-domain  ./scripts/bench-domain
	go build -o $(BINDIR)/report        ./scripts/report

report: build
	./$(BINDIR)/report

# Run quality + speed benchmarks on every available Ollama model, then regenerate dashboard
bench-all: build
	@[ -n "$(OLLAMA_MODELS)" ] || { echo "error: no Ollama models found — is Ollama running?"; exit 1; }
	@echo "models: $(OLLAMA_MODELS)\n"
	@for m in $(OLLAMA_MODELS); do \
		echo "=== bench-quality: $$m ==="; \
		./$(BINDIR)/bench-quality -provider ollama -model $$m || true; \
		echo ""; \
		echo "=== bench-speed: $$m ==="; \
		./$(BINDIR)/bench-speed -provider ollama -model $$m || true; \
		echo ""; \
	done
	@$(MAKE) report

# Quality only — faster, no speed variance runs
bench-quality-all: build
	@[ -n "$(OLLAMA_MODELS)" ] || { echo "error: no Ollama models found — is Ollama running?"; exit 1; }
	@echo "models: $(OLLAMA_MODELS)\n"
	@for m in $(OLLAMA_MODELS); do \
		echo "=== bench-quality: $$m ==="; \
		./$(BINDIR)/bench-quality -provider ollama -model $$m || true; \
		echo ""; \
	done
	@$(MAKE) report

# Speed only
bench-speed-all: build
	@[ -n "$(OLLAMA_MODELS)" ] || { echo "error: no Ollama models found — is Ollama running?"; exit 1; }
	@echo "models: $(OLLAMA_MODELS)\n"
	@for m in $(OLLAMA_MODELS); do \
		echo "=== bench-speed: $$m ==="; \
		./$(BINDIR)/bench-speed -provider ollama -model $$m || true; \
		echo ""; \
	done

clean:
	rm -rf $(BINDIR)

# Single-model smoke test (requires MODEL=<name>)
smoke:
	./$(BINDIR)/bench-speed  -provider ollama -model $(MODEL) -runs 1
	./$(BINDIR)/bench-quality -provider ollama -model $(MODEL)
	./$(BINDIR)/bench-domain  -provider ollama -model $(MODEL) -config prompts/domain.example.json
