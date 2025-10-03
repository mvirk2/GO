#!/bin/bash

echo "🚀 Setting up Production GraphQL Sampler"
echo "========================================"
echo ""

# Check if Go is installed
if ! command -v go &> /dev/null; then
    echo "❌ Go is not installed. Please install Go 1.21+ first."
    echo "   Visit: https://golang.org/dl/"
    exit 1
fi

GO_VERSION=$(go version | awk '{print $3}' | sed 's/go//')
echo "✅ Go version: $GO_VERSION"
echo ""

# Initialize Go module if not exists
if [ ! -f "go.mod" ]; then
    echo "📦 Initializing Go module..."
    go mod init graphql-sampler-pro
fi

# Download dependencies
echo "📦 Downloading dependencies..."
go mod download
go mod tidy

echo ""
echo "✅ Setup complete!"
echo ""
echo "🎯 Quick Start:"
echo "   1. Edit production-config.yaml with your GraphQL endpoint"
echo "   2. Add your Authorization token"
echo "   3. Run: go run main.go production-config.yaml"
echo ""
echo "📚 For more info, see README.md"
echo ""
echo "Happy testing! 🚀"