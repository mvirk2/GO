.PHONY: help setup run build test clean docker

help:
	@echo "🚀 Production GraphQL Sampler - Commands"
	@echo "========================================"
	@echo ""
	@echo "  make setup       - Install dependencies"
	@echo "  make run         - Run with production config"
	@echo "  make build       - Build binary"
	@echo "  make test        - Run quick smoke test"
	@echo "  make clean       - Clean build artifacts"
	@echo "  make docker      - Build Docker image"
	@echo ""

setup:
	@echo "📦 Installing dependencies..."
	@go mod download
	@go mod tidy
	@echo "✅ Setup complete!"

run:
	@echo "🚀 Running load test..."
	@go run main.go production-config.yaml

build:
	@echo "🔨 Building binary..."
	@go build -o graphql-sampler main.go
	@echo "✅ Binary created: ./graphql-sampler"

test:
	@echo "🧪 Running quick smoke test..."
	@go run main.go production-config.yaml

clean:
	@echo "🧹 Cleaning up..."
	@rm -f graphql-sampler
	@rm -f results.json
	@rm -f report.html
	@echo "✅ Clean complete!"

docker:
	@echo "🐳 Building Docker image..."
	@docker build -t graphql-sampler:latest .
	@echo "✅ Docker image built: graphql-sampler:latest"

install:
	@echo "📦 Installing globally..."
	@go install
	@echo "✅ Installed! Run: graphql-sampler production-config.yaml"