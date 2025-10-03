# 🚀 GraphQL Performance Tester

A comprehensive, production-ready GraphQL API load testing tool with beautiful HTML reports, percentile analysis, retry logic, and live progress tracking.

![Go Version](https://img.shields.io/badge/Go-1.18+-00ADD8?style=flat&logo=go)
![License](https://img.shields.io/badge/license-MIT-green)
![Status](https://img.shields.io/badge/status-active-success)

---

## 📋 Table of Contents

- [Features](#features)
- [What This Tool Does](#what-this-tool-does)
- [Installation](#installation)
- [Quick Start](#quick-start)
- [Configuration](#configuration)
- [Public APIs for Testing](#public-apis-for-testing)
- [Usage Examples](#usage-examples)
- [Understanding the Output](#understanding-the-output)
- [Advanced Features](#advanced-features)
- [Troubleshooting](#troubleshooting)

---

## ✨ Features

- 🔥 **Concurrent Load Testing** - Simulate multiple users with configurable "robots"
- 🔄 **Smart Retry Logic** - Exponential backoff for failed requests
- 📊 **HTML Reports** - Beautiful interactive reports with Chart.js
- 📈 **Percentile Analysis** - P50, P75, P90, P95, P99 metrics
- ⚡ **Live Progress Dashboard** - Real-time terminal updates with ETA
- ✅ **Query Validation** - Validates GraphQL syntax before testing
- 🔍 **Response Assertions** - Validate API responses match expectations
- 🎯 **Variable Substitution** - Dynamic query parameters
- 📦 **Multiple Output Formats** - JSON, HTML, and Terminal reports
- 🤖 **Robot Performance Tracking** - Individual robot statistics
- 💡 **Smart Recommendations** - Automated performance suggestions

---

## 🎯 What This Tool Does

This tool helps you:

1. **Test API Performance** - Measure response times under load
2. **Find Bottlenecks** - Identify slow queries and endpoints
3. **Validate Reliability** - Check success rates and error patterns
4. **Analyze Trends** - See how performance changes over time
5. **Generate Reports** - Create professional HTML reports for stakeholders
6. **Ensure SLA Compliance** - Verify your API meets performance requirements

### How It Works

```
┌─────────────────┐
│  Load Config    │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Validate Query  │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Spawn Robots    │ ───► 🤖 Robot 1 ───► Execute Tests ───┐
└────────┬────────┘      🤖 Robot 2 ───► Execute Tests ───┤
         │               🤖 Robot 3 ───► Execute Tests ───┤
         │               🤖 Robot N ───► Execute Tests ───┘
         │                                    │
         ▼                                    ▼
┌─────────────────┐                 ┌─────────────────┐
│ Collect Results │ ◄───────────────│ Track Metrics   │
└────────┬────────┘                 └─────────────────┘
         │
         ▼
┌─────────────────┐
│ Generate Report │ ───► 📄 HTML Report
└────────┬────────┘      📊 JSON Data
         │               🖥️  Terminal Dashboard
         ▼
┌─────────────────┐
│ Recommendations │
└─────────────────┘
```

---

## 📥 Installation

### Prerequisites

- **Go 1.18+** - [Download here](https://go.dev/doc/install)
- **Internet connection** - For testing public APIs

### Setup

```bash
# 1. Clone or download the repository
git clone https://github.com/yourusername/graphql-tester.git
cd graphql-tester

# 2. Initialize Go module
go mod init graphql-tester

# 3. Install dependencies
go get gopkg.in/yaml.v2

# 4. Verify installation
go version
```

---

## 🚀 Quick Start

### 1. Create a Configuration File

Save this as `test-config.yaml`:

```yaml
test_name: "My First GraphQL Test"
description: "Testing Countries API"

target:
  url: "https://countries.trevorblades.com/graphql"
  headers:
    Content-Type: "application/json"
  query: |
    query {
      country(code: "US") {
        name
        capital
        currency
      }
    }

variables: {}

load:
  robots: 3
  tests_per_robot: 10
  ramp_up_time: 0
  delay_between_tests: 100

thresholds:
  max_response_time: "2s"
  min_success_rate: 95.0

retry:
  enabled: true
  max_attempts: 3
  initial_delay_ms: 100
  max_delay_ms: 3000
  backoff_factor: 2.0

assertions: []

reporting:
  show_progress: false
  save_results: true
  results_file: "results.json"
  generate_html: true
  html_report_file: "report.html"
  show_charts: true
  chart_width: 50
  show_percentiles: true
  live_dashboard: true
```

### 2. Run the Test

```bash
go run main.go test-config.yaml
```

### 3. View Results

```bash
# Open HTML report in browser
open report.html        # macOS
xdg-open report.html    # Linux
start report.html       # Windows

# View JSON data
cat results.json | jq   # If you have jq installed
```

---

## ⚙️ Configuration

### Complete Configuration Options

```yaml
test_name: "Test Name"              # Display name for your test
description: "Test Description"      # What you're testing

target:
  url: "https://api.example.com/graphql"
  headers:                           # HTTP headers
    Authorization: "Bearer TOKEN"
    Content-Type: "application/json"
  query: |                           # GraphQL query
    query {
      user(id: ${userId}) {
        name
        email
      }
    }

variables:                           # Dynamic variables
  userId: [1, 2, 3, 4, 5]
  status: ["active", "inactive"]

load:
  robots: 5                          # Number of concurrent users
  tests_per_robot: 20                # Tests per robot
  ramp_up_time: 0                    # Seconds to ramp up (0 = instant)
  delay_between_tests: 100           # Milliseconds between requests

thresholds:
  max_response_time: "2s"            # Maximum acceptable response time
  min_success_rate: 95.0             # Minimum success rate (%)

retry:
  enabled: true                      # Enable retry logic
  max_attempts: 3                    # Maximum retry attempts
  initial_delay_ms: 100              # Initial retry delay
  max_delay_ms: 5000                 # Maximum retry delay
  backoff_factor: 2.0                # Exponential backoff multiplier

assertions:                          # Response validation
  - path: "user.email"
    contains: "@example.com"
  - path: "user.name"
    expected: "John Doe"

reporting:
  show_progress: false               # Show individual test progress
  save_results: true                 # Save JSON results
  results_file: "results.json"       # JSON output file
  generate_html: true                # Generate HTML report
  html_report_file: "report.html"    # HTML output file
  show_charts: true                  # Show terminal charts
  chart_width: 50                    # Terminal chart width
  show_percentiles: true             # Show percentile analysis
  live_dashboard: true               # Real-time progress bar
```

---

## 🔗 Public APIs for Testing

Here are ready-to-use configurations for popular public GraphQL APIs:

### 1. Countries API ✅ (No Auth)

```yaml
test_name: "Countries API Test"
description: "Testing country data queries"

target:
  url: "https://countries.trevorblades.com/graphql"
  headers:
    Content-Type: "application/json"
  query: |
    query {
      country(code: "${countryCode}") {
        name
        capital
        emoji
        currency
      }
    }

variables:
  countryCode: ["US", "GB", "IN", "JP", "DE"]

load:
  robots: 5
  tests_per_robot: 20
  ramp_up_time: 0
  delay_between_tests: 100

thresholds:
  max_response_time: "2s"
  min_success_rate: 95.0

retry:
  enabled: true
  max_attempts: 3
  initial_delay_ms: 100
  max_delay_ms: 3000
  backoff_factor: 2.0

assertions: []

reporting:
  show_progress: false
  save_results: true
  results_file: "countries_results.json"
  generate_html: true
  html_report_file: "countries_report.html"
  show_charts: true
  chart_width: 50
  show_percentiles: true
  live_dashboard: true
```

### 2. Rick and Morty API ✅ (No Auth)

```yaml
test_name: "Rick and Morty API Test"
description: "Testing character queries"

target:
  url: "https://rickandmortyapi.com/graphql"
  headers:
    Content-Type: "application/json"
  query: |
    query {
      character(id: ${characterId}) {
        name
        status
        species
        gender
      }
    }

variables:
  characterId: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]

load:
  robots: 4
  tests_per_robot: 25
  ramp_up_time: 0
  delay_between_tests: 150

thresholds:
  max_response_time: "2s"
  min_success_rate: 95.0

retry:
  enabled: true
  max_attempts: 3
  initial_delay_ms: 100
  max_delay_ms: 4000
  backoff_factor: 2.0

assertions: []

reporting:
  show_progress: false
  save_results: true
  results_file: "rickandmorty_results.json"
  generate_html: true
  html_report_file: "rickandmorty_report.html"
  show_charts: true
  chart_width: 50
  show_percentiles: true
  live_dashboard: true
```

### 3. Pokemon API ✅ (No Auth)

```yaml
test_name: "Pokemon API Test"
description: "Testing Pokemon data"

target:
  url: "https://graphql-pokemon2.vercel.app/"
  headers:
    Content-Type: "application/json"
  query: |
    query {
      pokemon(name: "${pokemonName}") {
        id
        name
        classification
        types
      }
    }

variables:
  pokemonName: ["Pikachu", "Charizard", "Bulbasaur", "Squirtle", "Mewtwo"]

load:
  robots: 5
  tests_per_robot: 20
  ramp_up_time: 0
  delay_between_tests: 100

thresholds:
  max_response_time: "2s"
  min_success_rate: 95.0

retry:
  enabled: true
  max_attempts: 3
  initial_delay_ms: 100
  max_delay_ms: 3000
  backoff_factor: 2.0

assertions: []

reporting:
  show_progress: false
  save_results: true
  results_file: "pokemon_results.json"
  generate_html: true
  html_report_file: "pokemon_report.html"
  show_charts: true
  chart_width: 50
  show_percentiles: true
  live_dashboard: true
```

---

## 📊 Understanding the Output

### Terminal Dashboard

```
🚀 Progress: [████████████████████░░░░░░░░░] 78.5% | ✅ 120 | ❌ 5 | ⏱️ 45s | ETA: 12s

============================================================
📊 PERFORMANCE DASHBOARD
============================================================

📋 TEST OVERVIEW
------------------------------
🎯 Total Tests:      150
✅ Success Rate:     98.0% (147/150)
🏆 Pass Rate:        96.7% (145/150)
⏱️  Avg Response:     245ms
🚀 Throughput:       3.33 tests/sec
📦 Data Transfer:    45682 bytes
⏲️  Total Duration:   45s

📈 PERCENTILE ANALYSIS
------------------------------
Min:  120ms
P50:  230ms (Median)
P75:  280ms
P90:  350ms
P95:  420ms
P99:  580ms
Max:  650ms

💡 RECOMMENDATIONS
------------------------------
🎉 Excellent performance! Consider stress testing
```

### HTML Report Features

- 📊 **Interactive Charts** - Pass/fail pie chart, response time line graph
- 📈 **Percentile Table** - Detailed performance breakdown
- 🎨 **Beautiful Design** - Modern gradient styling
- 📱 **Responsive Layout** - Works on all devices
- 💾 **Shareable** - Single HTML file, easy to share

---

## 🎓 Advanced Features

### Variable Substitution

Use `${variableName}` in queries:

```yaml
query: |
  query {
    user(id: ${userId}, status: "${userStatus}") {
      name
    }
  }

variables:
  userId: [1, 2, 3]
  userStatus: ["active", "inactive"]
```

### Response Assertions

Validate response structure and content:

```yaml
assertions:
  - path: "user.email"
    contains: "@company.com"
  - path: "user.age"
    expected: 25
  - path: "user.status"
    expected: "active"
```

### Retry Logic

Automatic retries with exponential backoff:

```yaml
retry:
  enabled: true
  max_attempts: 3          # Try up to 3 times
  initial_delay_ms: 100    # Start with 100ms delay
  max_delay_ms: 5000       # Cap at 5 seconds
  backoff_factor: 2.0      # Double delay each retry
```

**Retry Pattern:**
- Attempt 1: Immediate
- Attempt 2: Wait 100ms (100 × 2^0)
- Attempt 3: Wait 200ms (100 × 2^1)
- Attempt 4: Wait 400ms (100 × 2^2)

---

## 🐛 Troubleshooting

### "Query must start with 'query' or 'mutation'"

**Solution:** Ensure your query starts with the `query` keyword:

```yaml
query: |
  query {    # ← Must start with this
    user {
      name
    }
  }
```

### "Unbalanced braces"

**Solution:** Count your `{` and `}` - they must match:

```yaml
query: |
  query {
    user {
      name
    }  # ← Don't forget closing braces
  }
```

### High Failure Rate

**Solutions:**
1. Enable retry logic
2. Increase `max_response_time` threshold
3. Reduce number of robots
4. Increase `delay_between_tests`
5. Check if API has rate limits

### "connection refused" or "timeout"

**Solutions:**
1. Check internet connection
2. Verify API endpoint URL is correct
3. Check if API requires authentication
4. Try with a different public API first

---

## 📈 Performance Tips

1. **Start Small**
   - Begin with 2-3 robots
   - Run 10 tests per robot
   - Gradually increase load

2. **Monitor Percentiles**
   - P50 = typical user experience
   - P95/P99 = worst-case scenarios
   - Focus on P95 for SLAs

3. **Analyze Retry Rate**
   - High retries = network issues
   - Check retry analysis section
   - Consider infrastructure improvements

4. **Check Timeline**
   - Performance degrading over time = resource exhaustion
   - Consistent performance = good scalability

5. **Robot Performance**
   - Uneven robot performance = load balancing issues
   - Similar performance across robots = healthy system

---

## 📝 Example Use Cases

### 1. API Health Check
```bash
# Quick health check with minimal load
robots: 1
tests_per_robot: 10
```

### 2. Load Testing
```bash
# Simulate realistic load
robots: 20
tests_per_robot: 50
delay_between_tests: 100
```

### 3. Stress Testing
```bash
# Push API to limits
robots: 100
tests_per_robot: 100
delay_between_tests: 0
```

### 4. Endurance Testing
```bash
# Test stability over time
robots: 10
tests_per_robot: 1000
delay_between_tests: 500
```

---

## 🤝 Contributing

Contributions are welcome! Please feel free to submit issues or pull requests.

---

## 📄 License

MIT License - feel free to use this tool in your projects!

---

## 👤 Author

Created with ❤️ for testing GraphQL APIs efficiently

---

## 🙏 Acknowledgments

- Chart.js for beautiful visualizations
- Go community for excellent tooling
- Public GraphQL APIs for testing resources

---

## 📞 Support

For issues or questions:
- Open an issue on GitHub
- Check troubleshooting section above
- Review example configurations

---

**Happy Testing! 🚀**