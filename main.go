// PRODUCTION-GRADE GRAPHQL SAMPLER
// Built with Go's superpowers to destroy JMeter
// ================================================

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	
	"golang.org/x/time/rate"
	"gopkg.in/yaml.v2"
)

// ============================================================================
// CONFIGURATION
// ============================================================================

type Assertion struct {
	Path     string      `yaml:"path"`
	Expected interface{} `yaml:"expected"`
	Contains string      `yaml:"contains"`
}

type TestConfig struct {
	TestName    string `yaml:"test_name"`
	Description string `yaml:"description"`
	
	Target struct {
		URL     string            `yaml:"url"`
		Headers map[string]string `yaml:"headers"`
		Query   string            `yaml:"query"`
	} `yaml:"target"`
	
	Variables map[string][]interface{} `yaml:"variables"`
	
	Load struct {
		Robots            int `yaml:"robots"`
		TestsPerRobot     int `yaml:"tests_per_robot"`
		RampUpTime        int `yaml:"ramp_up_time"`
		DelayBetweenTests int `yaml:"delay_between_tests"`
	} `yaml:"load"`
	
	Connection struct {
		MaxIdleConns        int  `yaml:"max_idle_conns"`
		MaxIdleConnsPerHost int  `yaml:"max_idle_conns_per_host"`
		IdleConnTimeout     int  `yaml:"idle_conn_timeout"`
		HTTP2Enabled        bool `yaml:"http2_enabled"`
		RequestTimeout      int  `yaml:"request_timeout"`
		KeepAlive           int  `yaml:"keep_alive"`
	} `yaml:"connection"`
	
	RateLimit struct {
		Enabled        bool    `yaml:"enabled"`
		RequestsPerSec float64 `yaml:"requests_per_sec"`
		Burst          int     `yaml:"burst"`
	} `yaml:"rate_limit"`
	
	CircuitBreaker struct {
		Enabled           bool    `yaml:"enabled"`
		FailureThreshold  int     `yaml:"failure_threshold"`
		SuccessThreshold  int     `yaml:"success_threshold"`
		Timeout           int     `yaml:"timeout_seconds"`
		MaxFailureRate    float64 `yaml:"max_failure_rate"`
	} `yaml:"circuit_breaker"`
	
	GraphQL struct {
		ValidateSchema       bool   `yaml:"validate_schema"`
		IntrospectionURL     string `yaml:"introspection_url"`
		AnalyzeComplexity    bool   `yaml:"analyze_complexity"`
		MaxComplexity        int    `yaml:"max_complexity"`
		UsePersistedQueries  bool   `yaml:"use_persisted_queries"`
	} `yaml:"graphql"`
	
	Thresholds struct {
		MaxResponseTime string  `yaml:"max_response_time"`
		MinSuccessRate  float64 `yaml:"min_success_rate"`
	} `yaml:"thresholds"`
	
	Retry struct {
		Enabled        bool    `yaml:"enabled"`
		MaxAttempts    int     `yaml:"max_attempts"`
		InitialDelay   int     `yaml:"initial_delay_ms"`
		MaxDelay       int     `yaml:"max_delay_ms"`
		BackoffFactor  float64 `yaml:"backoff_factor"`
	} `yaml:"retry"`
	
	Assertions []Assertion `yaml:"assertions"`
	
	Reporting struct {
		ShowProgress    bool   `yaml:"show_progress"`
		SaveResults     bool   `yaml:"save_results"`
		ResultsFile     string `yaml:"results_file"`
		GenerateHTML    bool   `yaml:"generate_html"`
		HTMLReportFile  string `yaml:"html_report_file"`
		ShowCharts      bool   `yaml:"show_charts"`
		ChartWidth      int    `yaml:"chart_width"`
		ShowPercentiles bool   `yaml:"show_percentiles"`
		LiveDashboard   bool   `yaml:"live_dashboard"`
	} `yaml:"reporting"`
}

type TestResult struct {
	TestName         string                 `json:"test_name"`
	Success          bool                   `json:"success"`
	ResponseTime     time.Duration          `json:"response_time"`
	ResponseSize     int                    `json:"response_size"`
	RobotID          int                    `json:"robot_id"`
	Timestamp        time.Time              `json:"timestamp"`
	ErrorMessage     string                 `json:"error_message"`
	Passed           bool                   `json:"passed"`
	FailureReason    string                 `json:"failure_reason"`
	AssertionsPassed bool                   `json:"assertions_passed"`
	AssertionErrors  []string               `json:"assertion_errors"`
	ResponseData     map[string]interface{} `json:"response_data"`
	Attempts         int                    `json:"attempts"`
	QueryComplexity  int                    `json:"query_complexity"`
}

// ============================================================================
// CIRCUIT BREAKER
// ============================================================================

type CircuitBreaker struct {
	config          TestConfig
	failures        int64
	successes       int64
	state           string
	lastFailureTime time.Time
	mu              sync.RWMutex
}

func NewCircuitBreaker(config TestConfig) *CircuitBreaker {
	return &CircuitBreaker{
		config: config,
		state:  "closed",
	}
}

func (cb *CircuitBreaker) Call(fn func() error) error {
	if !cb.config.CircuitBreaker.Enabled {
		return fn()
	}
	
	cb.mu.RLock()
	state := cb.state
	cb.mu.RUnlock()
	
	if state == "open" {
		timeout := time.Duration(cb.config.CircuitBreaker.Timeout) * time.Second
		if time.Since(cb.lastFailureTime) > timeout {
			cb.mu.Lock()
			cb.state = "half-open"
			cb.mu.Unlock()
		} else {
			return fmt.Errorf("circuit breaker is OPEN - too many failures")
		}
	}
	
	err := fn()
	
	if err != nil {
		cb.recordFailure()
	} else {
		cb.recordSuccess()
	}
	
	return err
}

func (cb *CircuitBreaker) recordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	cb.failures++
	cb.lastFailureTime = time.Now()
	
	threshold := int64(cb.config.CircuitBreaker.FailureThreshold)
	if threshold == 0 {
		threshold = 5
	}
	
	if cb.failures >= threshold {
		cb.state = "open"
		fmt.Printf("\n🚨 CIRCUIT BREAKER OPENED - Too many failures (%d)\n", cb.failures)
	}
}

func (cb *CircuitBreaker) recordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	cb.successes++
	
	if cb.state == "half-open" {
		successThreshold := int64(cb.config.CircuitBreaker.SuccessThreshold)
		if successThreshold == 0 {
			successThreshold = 2
		}
		
		if cb.successes >= successThreshold {
			cb.state = "closed"
			cb.failures = 0
			cb.successes = 0
			fmt.Println("\n✅ CIRCUIT BREAKER CLOSED - Service recovered")
		}
	}
}

func (cb *CircuitBreaker) GetState() string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// ============================================================================
// RATE LIMITER
// ============================================================================

type RateLimiter struct {
	limiter *rate.Limiter
	enabled bool
}

func NewRateLimiter(config TestConfig) *RateLimiter {
	if !config.RateLimit.Enabled {
		return &RateLimiter{enabled: false}
	}
	
	rps := config.RateLimit.RequestsPerSec
	if rps <= 0 {
		rps = 10
	}
	
	burst := config.RateLimit.Burst
	if burst <= 0 {
		burst = int(rps)
	}
	
	return &RateLimiter{
		limiter: rate.NewLimiter(rate.Limit(rps), burst),
		enabled: true,
	}
}

func (rl *RateLimiter) Wait(ctx context.Context) error {
	if !rl.enabled {
		return nil
	}
	return rl.limiter.Wait(ctx)
}

// ============================================================================
// SCHEMA INTROSPECTOR
// ============================================================================

type SchemaIntrospector struct {
	config TestConfig
	schema map[string]interface{}
	mu     sync.RWMutex
}

func NewSchemaIntrospector(config TestConfig) *SchemaIntrospector {
	return &SchemaIntrospector{
		config: config,
	}
}

func (si *SchemaIntrospector) FetchSchema() error {
	if !si.config.GraphQL.ValidateSchema {
		return nil
	}
	
	introspectionQuery := `
	query IntrospectionQuery {
		__schema {
			queryType { name }
			mutationType { name }
			types {
				name
				kind
				description
			}
		}
	}
	`
	
	url := si.config.GraphQL.IntrospectionURL
	if url == "" {
		url = si.config.Target.URL
	}
	
	requestBody := map[string]interface{}{"query": introspectionQuery}
	jsonData, _ := json.Marshal(requestBody)
	
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	
	req.Header.Set("Content-Type", "application/json")
	for key, value := range si.config.Target.Headers {
		req.Header.Set(key, value)
	}
	
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	
	body, _ := io.ReadAll(resp.Body)
	
	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return err
	}
	
	si.mu.Lock()
	si.schema = result
	si.mu.Unlock()
	
	return nil
}

func (si *SchemaIntrospector) AnalyzeComplexity(query string) int {
	if !si.config.GraphQL.AnalyzeComplexity {
		return 0
	}
	
	complexity := 0
	depth := 0
	maxDepth := 0
	
	for _, char := range query {
		switch char {
		case '{':
			depth++
			if depth > maxDepth {
				maxDepth = depth
			}
		case '}':
			depth--
		}
	}
	
	fieldCount := strings.Count(query, "\n")
	complexity = fieldCount + (maxDepth * 10)
	
	return complexity
}

// ============================================================================
// HTTP CLIENT
// ============================================================================

type AdvancedHTTPClient struct {
	client *http.Client
	config TestConfig
}

func NewAdvancedHTTPClient(config TestConfig) *AdvancedHTTPClient {
	maxIdle := config.Connection.MaxIdleConns
	if maxIdle == 0 {
		maxIdle = 100
	}
	
	maxIdlePerHost := config.Connection.MaxIdleConnsPerHost
	if maxIdlePerHost == 0 {
		maxIdlePerHost = 10
	}
	
	idleTimeout := config.Connection.IdleConnTimeout
	if idleTimeout == 0 {
		idleTimeout = 90
	}
	
	requestTimeout := config.Connection.RequestTimeout
	if requestTimeout == 0 {
		requestTimeout = 30
	}
	
	transport := &http.Transport{
		MaxIdleConns:        maxIdle,
		MaxIdleConnsPerHost: maxIdlePerHost,
		IdleConnTimeout:     time.Duration(idleTimeout) * time.Second,
		DisableKeepAlives:   false,
		DisableCompression:  false,
		ForceAttemptHTTP2:   config.Connection.HTTP2Enabled,
	}
	
	return &AdvancedHTTPClient{
		client: &http.Client{
			Transport: transport,
			Timeout:   time.Duration(requestTimeout) * time.Second,
		},
		config: config,
	}
}

func (ahc *AdvancedHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return ahc.client.Do(req)
}

// ============================================================================
// LIVE PROGRESS TRACKER
// ============================================================================

type LiveProgressTracker struct {
	totalTests     int32
	completedTests int32
	passedTests    int32
	failedTests    int32
	startTime      time.Time
}

func NewLiveProgressTracker(total int) *LiveProgressTracker {
	return &LiveProgressTracker{
		totalTests: int32(total),
		startTime:  time.Now(),
	}
}

func (lpt *LiveProgressTracker) UpdateProgress(passed bool) {
	atomic.AddInt32(&lpt.completedTests, 1)
	if passed {
		atomic.AddInt32(&lpt.passedTests, 1)
	} else {
		atomic.AddInt32(&lpt.failedTests, 1)
	}
}

func (lpt *LiveProgressTracker) DisplayLive() {
	completed := atomic.LoadInt32(&lpt.completedTests)
	passed := atomic.LoadInt32(&lpt.passedTests)
	failed := atomic.LoadInt32(&lpt.failedTests)
	total := lpt.totalTests
	
	percentage := float64(completed) / float64(total) * 100
	elapsed := time.Since(lpt.startTime)
	
	var eta time.Duration
	if completed > 0 {
		avgTimePerTest := elapsed / time.Duration(completed)
		remaining := total - completed
		eta = avgTimePerTest * time.Duration(remaining)
	}
	
	barWidth := 40
	filledWidth := int(percentage * float64(barWidth) / 100)
	bar := strings.Repeat("█", filledWidth) + strings.Repeat("░", barWidth-filledWidth)
	
	fmt.Printf("\r🚀 Progress: [%s] %.1f%% | ✅ %d | ❌ %d | ⏱️ %v | ETA: %v   ",
		bar, percentage, passed, failed, elapsed.Round(time.Second), eta.Round(time.Second))
}

// ============================================================================
// PERCENTILE CALCULATOR
// ============================================================================

type PercentileCalculator struct{}

func (pc *PercentileCalculator) Calculate(results []TestResult) map[string]time.Duration {
	if len(results) == 0 {
		return map[string]time.Duration{}
	}
	
	times := make([]time.Duration, len(results))
	for i, result := range results {
		times[i] = result.ResponseTime
	}
	sort.Slice(times, func(i, j int) bool {
		return times[i] < times[j]
	})
	
	return map[string]time.Duration{
		"P50": pc.percentile(times, 50),
		"P75": pc.percentile(times, 75),
		"P90": pc.percentile(times, 90),
		"P95": pc.percentile(times, 95),
		"P99": pc.percentile(times, 99),
		"Min": times[0],
		"Max": times[len(times)-1],
	}
}

func (pc *PercentileCalculator) percentile(sortedTimes []time.Duration, p float64) time.Duration {
	if len(sortedTimes) == 0 {
		return 0
	}
	index := int(math.Ceil(float64(len(sortedTimes))*p/100)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sortedTimes) {
		index = len(sortedTimes) - 1
	}
	return sortedTimes[index]
}

// ============================================================================
// HTML REPORT GENERATOR
// ============================================================================

type HTMLReportGenerator struct {
	Config TestConfig
}

func NewHTMLReportGenerator(config TestConfig) *HTMLReportGenerator {
	return &HTMLReportGenerator{Config: config}
}

func (hrg *HTMLReportGenerator) Generate(results []TestResult, duration time.Duration, percentiles map[string]time.Duration) error {
	html := hrg.generateHTML(results, duration, percentiles)
	return os.WriteFile(hrg.Config.Reporting.HTMLReportFile, []byte(html), 0644)
}

func (hrg *HTMLReportGenerator) generateHTML(results []TestResult, duration time.Duration, percentiles map[string]time.Duration) string {
	totalTests := len(results)
	passed := 0
	failed := 0
	totalResponseTime := time.Duration(0)
	
	for _, result := range results {
		if result.Passed {
			passed++
		} else {
			failed++
		}
		totalResponseTime += result.ResponseTime
	}
	
	passRate := float64(passed) / float64(totalTests) * 100
	avgResponseTime := totalResponseTime / time.Duration(totalTests)
	
	responseTimeData := ""
	for i, result := range results {
		if i > 0 {
			responseTimeData += ","
		}
		responseTimeData += fmt.Sprintf("%d", result.ResponseTime.Milliseconds())
	}
	
	html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
    <title>GraphQL Performance Report - %s</title>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { 
            font-family: 'Segoe UI', system-ui, sans-serif;
            background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
            padding: 20px;
        }
        .container {
            max-width: 1400px;
            margin: 0 auto;
            background: white;
            border-radius: 20px;
            box-shadow: 0 20px 60px rgba(0,0,0,0.3);
            overflow: hidden;
        }
        .header {
            background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
            color: white;
            padding: 40px;
            text-align: center;
        }
        .header h1 { font-size: 2.5em; margin-bottom: 10px; }
        .stats-grid {
            display: grid;
            grid-template-columns: repeat(auto-fit, minmax(250px, 1fr));
            gap: 20px;
            padding: 40px;
            background: #f8f9fa;
        }
        .stat-card {
            background: white;
            padding: 25px;
            border-radius: 15px;
            box-shadow: 0 4px 6px rgba(0,0,0,0.1);
            transition: transform 0.3s;
        }
        .stat-card:hover { transform: translateY(-5px); }
        .stat-value {
            font-size: 2.5em;
            font-weight: bold;
            color: #667eea;
            margin: 10px 0;
        }
        .stat-label {
            font-size: 0.9em;
            color: #666;
            text-transform: uppercase;
        }
        .charts-section { padding: 40px; }
        .chart-container {
            margin-bottom: 40px;
            background: white;
            padding: 30px;
            border-radius: 15px;
            box-shadow: 0 4px 6px rgba(0,0,0,0.1);
        }
        .chart-title {
            font-size: 1.5em;
            margin-bottom: 20px;
            color: #333;
            font-weight: 600;
        }
        .percentiles-table {
            width: 100%%;
            border-collapse: collapse;
            margin: 20px 0;
        }
        .percentiles-table th,
        .percentiles-table td {
            padding: 15px;
            text-align: left;
            border-bottom: 1px solid #eee;
        }
        .percentiles-table th {
            background: #667eea;
            color: white;
            font-weight: 600;
        }
        .success { color: #28a745; }
        .failure { color: #dc3545; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🚀 Production GraphQL Performance Report</h1>
            <p>%s</p>
            <p style="font-size: 0.9em; margin-top: 10px;">Generated: %s</p>
        </div>
        
        <div class="stats-grid">
            <div class="stat-card">
                <div class="stat-label">Total Tests</div>
                <div class="stat-value">%d</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Pass Rate</div>
                <div class="stat-value" style="color: %s">%.1f%%%%</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Avg Response</div>
                <div class="stat-value">%v</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Duration</div>
                <div class="stat-value">%v</div>
            </div>
        </div>
        
        <div class="charts-section">
            <div class="chart-container">
                <div class="chart-title">📊 Pass/Fail Distribution</div>
                <canvas id="passFailChart" height="100"></canvas>
            </div>
            
            <div class="chart-container">
                <div class="chart-title">⏱️ Response Time Trend</div>
                <canvas id="responseTimeChart" height="100"></canvas>
            </div>
            
            <div class="chart-container">
                <div class="chart-title">📈 Percentile Analysis</div>
                <table class="percentiles-table">
                    <thead><tr><th>Percentile</th><th>Response Time</th></tr></thead>
                    <tbody>
                        <tr><td>Minimum</td><td>%v</td></tr>
                        <tr><td>P50 (Median)</td><td>%v</td></tr>
                        <tr><td>P75</td><td>%v</td></tr>
                        <tr><td>P90</td><td>%v</td></tr>
                        <tr><td>P95</td><td>%v</td></tr>
                        <tr><td>P99</td><td>%v</td></tr>
                        <tr><td>Maximum</td><td>%v</td></tr>
                    </tbody>
                </table>
            </div>
        </div>
    </div>
    
    <script>
        new Chart(document.getElementById('passFailChart'), {
            type: 'doughnut',
            data: {
                labels: ['Passed', 'Failed'],
                datasets: [{
                    data: [%d, %d],
                    backgroundColor: ['#28a745', '#dc3545']
                }]
            },
            options: { responsive: true, plugins: { legend: { position: 'bottom' }}}
        });
        
        new Chart(document.getElementById('responseTimeChart'), {
            type: 'line',
            data: {
                labels: Array.from({length: %d}, (_, i) => i + 1),
                datasets: [{
                    label: 'Response Time (ms)',
                    data: [%s],
                    borderColor: '#667eea',
                    backgroundColor: 'rgba(102, 126, 234, 0.1)',
                    tension: 0.4,
                    fill: true
                }]
            },
            options: {
                responsive: true,
                plugins: { legend: { display: false }},
                scales: {
                    y: { beginAtZero: true, title: { display: true, text: 'Milliseconds' }},
                    x: { title: { display: true, text: 'Test Number' }}
                }
            }
        });
    </script>
</body>
</html>`,
		hrg.Config.TestName,
		hrg.Config.Description,
		time.Now().Format("2006-01-02 15:04:05"),
		totalTests,
		map[bool]string{true: "#28a745", false: "#dc3545"}[passRate >= 95],
		passRate,
		avgResponseTime,
		duration.Round(time.Second),
		percentiles["Min"],
		percentiles["P50"],
		percentiles["P75"],
		percentiles["P90"],
		percentiles["P95"],
		percentiles["P99"],
		percentiles["Max"],
		passed,
		failed,
		totalTests,
		responseTimeData,
	)
	
	return html
}

// ============================================================================
// RETRY HANDLER
// ============================================================================

type RetryHandler struct {
	config TestConfig
}

func NewRetryHandler(config TestConfig) *RetryHandler {
	return &RetryHandler{config: config}
}

func (rh *RetryHandler) ExecuteWithRetry(fn func() (TestResult, error)) TestResult {
	if !rh.config.Retry.Enabled {
		result, _ := fn()
		result.Attempts = 1
		return result
	}
	
	maxAttempts := rh.config.Retry.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	
	initialDelay := time.Duration(rh.config.Retry.InitialDelay) * time.Millisecond
	if initialDelay == 0 {
		initialDelay = 100 * time.Millisecond
	}
	
	maxDelay := time.Duration(rh.config.Retry.MaxDelay) * time.Millisecond
	if maxDelay == 0 {
		maxDelay = 5 * time.Second
	}
	
	backoffFactor := rh.config.Retry.BackoffFactor
	if backoffFactor == 0 {
		backoffFactor = 2.0
	}
	
	var result TestResult
	var err error
	
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		result, err = fn()
		result.Attempts = attempt
		
		if err == nil && result.Success {
			return result
		}
		
		if attempt < maxAttempts {
			delay := time.Duration(float64(initialDelay) * math.Pow(backoffFactor, float64(attempt-1)))
			if delay > maxDelay {
				delay = maxDelay
			}
			time.Sleep(delay)
		}
	}
	
	return result
}

// ============================================================================
// VALIDATORS
// ============================================================================

type QueryValidator struct{}

func NewQueryValidator() *QueryValidator {
	return &QueryValidator{}
}

func (qv *QueryValidator) ValidateQuery(query string) (bool, []string) {
	var errors []string
	cleanQuery := strings.TrimSpace(query)
	
	if cleanQuery == "" {
		errors = append(errors, "Query is empty")
	}
	
	if !strings.HasPrefix(cleanQuery, "query") && !strings.HasPrefix(cleanQuery, "mutation") && !strings.HasPrefix(cleanQuery, "subscription") {
		errors = append(errors, "Query must start with 'query', 'mutation', or 'subscription'")
	}
	
	openBraces := strings.Count(cleanQuery, "{")
	closeBraces := strings.Count(cleanQuery, "}")
	
	if openBraces == 0 || closeBraces == 0 {
		errors = append(errors, "Query missing braces { }")
	} else if openBraces != closeBraces {
		errors = append(errors, fmt.Sprintf("Unbalanced braces: %d opening, %d closing", openBraces, closeBraces))
	}
	
	return len(errors) == 0, errors
}

type VariableSubstitutor struct {
	variables map[string][]interface{}
	index     int
	mu        sync.Mutex
}

func NewVariableSubstitutor(variables map[string][]interface{}) *VariableSubstitutor {
	return &VariableSubstitutor{
		variables: variables,
		index:     0,
	}
}

func (vs *VariableSubstitutor) SubstituteVariables(query string) string {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	
	result := query
	for varName, values := range vs.variables {
		if len(values) == 0 {
			continue
		}
		value := values[vs.index%len(values)]
		placeholder := fmt.Sprintf("${%s}", varName)
		result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", value))
	}
	vs.index++
	return result
}

type ThresholdChecker struct {
	maxResponseTime time.Duration
	minSuccessRate  float64
}

func NewThresholdChecker(maxResponseTimeStr string, minSuccessRate float64) (*ThresholdChecker, error) {
	maxTime, err := time.ParseDuration(maxResponseTimeStr)
	if err != nil {
		maxTime = 5 * time.Second
	}
	return &ThresholdChecker{
		maxResponseTime: maxTime,
		minSuccessRate:  minSuccessRate,
	}, nil
}

func (tc *ThresholdChecker) CheckResult(result *TestResult) {
	if result.ResponseTime > tc.maxResponseTime {
		result.Passed = false
		result.FailureReason = fmt.Sprintf("Response time %v exceeds threshold %v", 
			result.ResponseTime, tc.maxResponseTime)
		return
	}
	if !result.Success {
		result.Passed = false
		result.FailureReason = "Request failed: " + result.ErrorMessage
		return
	}
	if !result.AssertionsPassed {
		result.Passed = false
		result.FailureReason = "Assertions failed"
		return
	}
	result.Passed = true
}

type AssertionValidator struct {
	assertions []Assertion
}

func NewAssertionValidator(config TestConfig) *AssertionValidator {
	return &AssertionValidator{
		assertions: config.Assertions,
	}
}

func (av *AssertionValidator) ValidateResponse(responseData map[string]interface{}) (bool, []string) {
	var errors []string
	for _, assertion := range av.assertions {
		value := av.getValueByPath(responseData, assertion.Path)
		if assertion.Expected != nil {
			if value != assertion.Expected {
				errors = append(errors, fmt.Sprintf("Assertion failed: %s expected '%v', got '%v'", 
					assertion.Path, assertion.Expected, value))
			}
		}
		if assertion.Contains != "" {
			if strValue, ok := value.(string); ok {
				if !strings.Contains(strValue, assertion.Contains) {
					errors = append(errors, fmt.Sprintf("Assertion failed: %s should contain '%s'", 
						assertion.Path, assertion.Contains))
				}
			}
		}
	}
	return len(errors) == 0, errors
}

func (av *AssertionValidator) getValueByPath(data map[string]interface{}, path string) interface{} {
	parts := strings.Split(path, ".")
	current := data
	for i, part := range parts {
		if i == len(parts)-1 {
			return current[part]
		}
		if next, ok := current[part].(map[string]interface{}); ok {
			current = next
		} else {
			return nil
		}
	}
	return nil
}

// ============================================================================
// DASHBOARD
// ============================================================================

type Dashboard struct {
	ChartWidth int
}

func NewDashboard(width int) *Dashboard {
	if width == 0 {
		width = 50
	}
	return &Dashboard{ChartWidth: width}
}

func (d *Dashboard) GenerateReport(results []TestResult, duration time.Duration, percentiles map[string]time.Duration, circuitBreakerState string) {
	fmt.Println("\n\n" + strings.Repeat("=", 70))
	fmt.Println("📊 PRODUCTION GRAPHQL PERFORMANCE REPORT")
	fmt.Println(strings.Repeat("=", 70))
	
	d.showOverview(results, duration, circuitBreakerState)
	d.showPercentiles(percentiles)
	d.showDistribution(results)
	d.showRecommendations(results, percentiles)
	
	fmt.Println(strings.Repeat("=", 70))
}

func (d *Dashboard) showOverview(results []TestResult, duration time.Duration, cbState string) {
	fmt.Println("\n📋 TEST SUMMARY")
	fmt.Println(strings.Repeat("-", 40))
	
	total := len(results)
	passed := 0
	failed := 0
	totalResponseTime := time.Duration(0)
	totalBytes := int64(0)
	retried := 0
	
	for _, r := range results {
		if r.Passed {
			passed++
		} else {
			failed++
		}
		totalResponseTime += r.ResponseTime
		totalBytes += int64(r.ResponseSize)
		if r.Attempts > 1 {
			retried++
		}
	}
	
	passRate := float64(passed) / float64(total) * 100
	avgResponse := totalResponseTime / time.Duration(total)
	throughput := float64(total) / duration.Seconds()
	
	fmt.Printf("🎯 Total Tests:        %d\n", total)
	fmt.Printf("✅ Passed:             %d (%.1f%%)\n", passed, passRate)
	fmt.Printf("❌ Failed:             %d\n", failed)
	fmt.Printf("⏱️  Avg Response:       %v\n", avgResponse)
	fmt.Printf("🚀 Throughput:         %.2f req/sec\n", throughput)
	fmt.Printf("📦 Data Transferred:   %.2f MB\n", float64(totalBytes)/(1024*1024))
	fmt.Printf("⏲️  Total Duration:     %v\n", duration.Round(time.Second))
	
	if retried > 0 {
		fmt.Printf("🔄 Retried Tests:      %d\n", retried)
	}
	
	if cbState != "" && cbState != "closed" {
		fmt.Printf("🔌 Circuit Breaker:    %s\n", strings.ToUpper(cbState))
	}
}

func (d *Dashboard) showPercentiles(percentiles map[string]time.Duration) {
	fmt.Println("\n📈 RESPONSE TIME PERCENTILES")
	fmt.Println(strings.Repeat("-", 40))
	
	fmt.Printf("Min:  %8v\n", percentiles["Min"])
	fmt.Printf("P50:  %8v  (Median)\n", percentiles["P50"])
	fmt.Printf("P75:  %8v\n", percentiles["P75"])
	fmt.Printf("P90:  %8v\n", percentiles["P90"])
	fmt.Printf("P95:  %8v\n", percentiles["P95"])
	fmt.Printf("P99:  %8v\n", percentiles["P99"])
	fmt.Printf("Max:  %8v\n", percentiles["Max"])
}

func (d *Dashboard) showDistribution(results []TestResult) {
	fmt.Println("\n⏱️  RESPONSE TIME DISTRIBUTION")
	fmt.Println(strings.Repeat("-", 40))
	
	buckets := map[string]int{
		"0-100ms":   0,
		"100-500ms": 0,
		"500ms-1s":  0,
		"1s-2s":     0,
		"2s+":       0,
	}
	
	for _, r := range results {
		ms := r.ResponseTime.Milliseconds()
		switch {
		case ms <= 100:
			buckets["0-100ms"]++
		case ms <= 500:
			buckets["100-500ms"]++
		case ms <= 1000:
			buckets["500ms-1s"]++
		case ms <= 2000:
			buckets["1s-2s"]++
		default:
			buckets["2s+"]++
		}
	}
	
	maxCount := 0
	for _, count := range buckets {
		if count > maxCount {
			maxCount = count
		}
	}
	
	order := []string{"0-100ms", "100-500ms", "500ms-1s", "1s-2s", "2s+"}
	for _, bucket := range order {
		count := buckets[bucket]
		barWidth := 0
		if maxCount > 0 {
			barWidth = int(float64(count) / float64(maxCount) * 30)
		}
		
		bar := strings.Repeat("█", barWidth) + strings.Repeat("░", 30-barWidth)
		fmt.Printf("%-10s [%s] %4d\n", bucket, bar, count)
	}
}

func (d *Dashboard) showRecommendations(results []TestResult, percentiles map[string]time.Duration) {
	fmt.Println("\n💡 RECOMMENDATIONS")
	fmt.Println(strings.Repeat("-", 40))
	
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	
	passRate := float64(passed) / float64(len(results)) * 100
	p95 := percentiles["P95"]
	
	if passRate < 95 {
		fmt.Println("⚠️  Pass rate below 95% - Investigate failures")
	}
	if p95 > 1*time.Second {
		fmt.Println("🐌 P95 latency high - Optimize queries")
	}
	if passRate >= 99 && p95 < 500*time.Millisecond {
		fmt.Println("🎉 Excellent! Ready for production")
	}
	if passRate >= 95 && passRate < 99 {
		fmt.Println("👍 Good performance - Monitor edge cases")
	}
}

// ============================================================================
// MAIN SAMPLER
// ============================================================================

type ProductionGraphQLSampler struct {
	Config              TestConfig
	Validator           *QueryValidator
	VariableSubstitutor *VariableSubstitutor
	ThresholdChecker    *ThresholdChecker
	AssertionValidator  *AssertionValidator
	RetryHandler        *RetryHandler
	HTTPClient          *AdvancedHTTPClient
	CircuitBreaker      *CircuitBreaker
	RateLimiter         *RateLimiter
	SchemaIntrospector  *SchemaIntrospector
}

func NewProductionGraphQLSampler(config TestConfig) (*ProductionGraphQLSampler, error) {
	thresholdChecker, _ := NewThresholdChecker(
		config.Thresholds.MaxResponseTime,
		config.Thresholds.MinSuccessRate,
	)
	
	return &ProductionGraphQLSampler{
		Config:              config,
		Validator:           NewQueryValidator(),
		VariableSubstitutor: NewVariableSubstitutor(config.Variables),
		ThresholdChecker:    thresholdChecker,
		AssertionValidator:  NewAssertionValidator(config),
		RetryHandler:        NewRetryHandler(config),
		HTTPClient:          NewAdvancedHTTPClient(config),
		CircuitBreaker:      NewCircuitBreaker(config),
		RateLimiter:         NewRateLimiter(config),
		SchemaIntrospector:  NewSchemaIntrospector(config),
	}, nil
}

func (s *ProductionGraphQLSampler) DoTest(robotID int) TestResult {
	return s.RetryHandler.ExecuteWithRetry(func() (TestResult, error) {
		return s.executeTest(robotID)
	})
}

func (s *ProductionGraphQLSampler) executeTest(robotID int) (TestResult, error) {
	startTime := time.Now()
	result := TestResult{
		TestName:  s.Config.TestName,
		RobotID:   robotID,
		Timestamp: startTime,
	}
	
	ctx := context.Background()
	if err := s.RateLimiter.Wait(ctx); err != nil {
		result.Success = false
		result.ErrorMessage = "Rate limit error: " + err.Error()
		return result, err
	}
	
	err := s.CircuitBreaker.Call(func() error {
		valid, errors := s.Validator.ValidateQuery(s.Config.Target.Query)
		if !valid {
			result.Success = false
			result.ErrorMessage = "Validation failed: " + strings.Join(errors, "; ")
			return fmt.Errorf("validation failed")
		}
		
		if s.Config.GraphQL.AnalyzeComplexity {
			complexity := s.SchemaIntrospector.AnalyzeComplexity(s.Config.Target.Query)
			result.QueryComplexity = complexity
			
			if s.Config.GraphQL.MaxComplexity > 0 && complexity > s.Config.GraphQL.MaxComplexity {
				result.Success = false
				result.ErrorMessage = fmt.Sprintf("Query complexity %d exceeds max %d", complexity, s.Config.GraphQL.MaxComplexity)
				return fmt.Errorf("complexity exceeded")
			}
		}
		
		finalQuery := s.VariableSubstitutor.SubstituteVariables(s.Config.Target.Query)
		
		requestBody := map[string]interface{}{"query": finalQuery}
		jsonData, _ := json.Marshal(requestBody)
		
		request, err := http.NewRequest("POST", s.Config.Target.URL, bytes.NewBuffer(jsonData))
		if err != nil {
			result.Success = false
			result.ErrorMessage = err.Error()
			return err
		}
		
		request.Header.Set("Content-Type", "application/json")
		for key, value := range s.Config.Target.Headers {
			request.Header.Set(key, value)
		}
		
		response, err := s.HTTPClient.Do(request)
		if err != nil {
			result.Success = false
			result.ErrorMessage = err.Error()
			return err
		}
		defer response.Body.Close()
		
		responseBody, _ := io.ReadAll(response.Body)
		result.ResponseTime = time.Since(startTime)
		result.ResponseSize = len(responseBody)
		
		var graphqlResponse struct {
			Data   map[string]interface{} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		
		json.Unmarshal(responseBody, &graphqlResponse)
		
		if len(graphqlResponse.Errors) > 0 {
			result.Success = false
			result.ErrorMessage = graphqlResponse.Errors[0].Message
			return fmt.Errorf("graphql error: %s", result.ErrorMessage)
		} else {
			result.Success = true
			result.ResponseData = graphqlResponse.Data
		}
		
		if len(s.Config.Assertions) > 0 {
			assertionsPassed, assertionErrors := s.AssertionValidator.ValidateResponse(graphqlResponse.Data)
			result.AssertionsPassed = assertionsPassed
			result.AssertionErrors = assertionErrors
		} else {
			result.AssertionsPassed = true
		}
		
		s.ThresholdChecker.CheckResult(&result)
		
		return nil
	})
	
	if err != nil && result.ErrorMessage == "" {
		result.ErrorMessage = err.Error()
		result.Success = false
	}
	
	result.ResponseTime = time.Since(startTime)
	s.ThresholdChecker.CheckResult(&result)
	
	return result, err
}

// ============================================================================
// MAIN
// ============================================================================

func main() {
	fmt.Println("🚀 PRODUCTION-GRADE GRAPHQL SAMPLER")
	fmt.Println("   Built with Go • Faster than JMeter • Cloud-Native")
	fmt.Println()
	
	if len(os.Args) < 2 {
		fmt.Println("❌ Usage: go run main.go <config.yaml>")
		fmt.Println("\nExample: go run main.go production-config.yaml")
		return
	}
	
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Printf("❌ Error reading config: %v\n", err)
		return
	}
	
	var config TestConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		fmt.Printf("❌ Error parsing config: %v\n", err)
		return
	}
	
	sampler, err := NewProductionGraphQLSampler(config)
	if err != nil {
		fmt.Printf("❌ Error creating sampler: %v\n", err)
		return
	}
	
	if config.GraphQL.ValidateSchema {
		fmt.Println("🔍 Fetching GraphQL schema...")
		if err := sampler.SchemaIntrospector.FetchSchema(); err != nil {
			fmt.Printf("⚠️  Warning: Could not fetch schema: %v\n", err)
		} else {
			fmt.Println("✅ Schema fetched successfully")
		}
	}
	
	fmt.Println("🔍 Validating query...")
	valid, errors := sampler.Validator.ValidateQuery(config.Target.Query)
	if !valid {
		fmt.Println("❌ Validation failed:")
		for _, err := range errors {
			fmt.Println("  ", err)
		}
		return
	}
	fmt.Println("✅ Query validated")
	
	fmt.Printf("\n📋 Configuration:\n")
	fmt.Printf("   Robots: %d\n", config.Load.Robots)
	fmt.Printf("   Tests per robot: %d\n", config.Load.TestsPerRobot)
	fmt.Printf("   Total tests: %d\n", config.Load.Robots*config.Load.TestsPerRobot)
	
	if config.Connection.HTTP2Enabled {
		fmt.Println("   ✅ HTTP/2 enabled")
	}
	if config.RateLimit.Enabled {
		fmt.Printf("   ⏱️  Rate limit: %.0f req/sec\n", config.RateLimit.RequestsPerSec)
	}
	if config.CircuitBreaker.Enabled {
		fmt.Printf("   🔌 Circuit breaker: enabled (threshold: %d)\n", config.CircuitBreaker.FailureThreshold)
	}
	if config.Retry.Enabled {
		fmt.Printf("   🔄 Retry: enabled (max %d attempts)\n", config.Retry.MaxAttempts)
	}
	
	fmt.Printf("\n🚀 Starting load test...\n\n")
	
	totalTests := config.Load.Robots * config.Load.TestsPerRobot
	
	var progressTracker *LiveProgressTracker
	if config.Reporting.LiveDashboard {
		progressTracker = NewLiveProgressTracker(totalTests)
	}
	
	startTime := time.Now()
	results := make(chan TestResult, totalTests)
	var wg sync.WaitGroup
	
	for robotID := 1; robotID <= config.Load.Robots; robotID++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			
			if config.Load.RampUpTime > 0 {
				delay := time.Duration(config.Load.RampUpTime) * time.Millisecond / time.Duration(config.Load.Robots)
				time.Sleep(delay * time.Duration(id-1))
			}
			
			for i := 0; i < config.Load.TestsPerRobot; i++ {
				result := sampler.DoTest(id)
				results <- result
				
				if config.Reporting.LiveDashboard && progressTracker != nil {
					progressTracker.UpdateProgress(result.Passed)
					progressTracker.DisplayLive()
				} else if config.Reporting.ShowProgress {
					status := "✅"
					if !result.Passed {
						status = "❌"
					}
					fmt.Printf("%s Robot #%d: %v\n", status, id, result.ResponseTime)
				}
				
				if config.Load.DelayBetweenTests > 0 {
					time.Sleep(time.Duration(config.Load.DelayBetweenTests) * time.Millisecond)
				}
			}
		}(robotID)
	}
	
	wg.Wait()
	close(results)
	testDuration := time.Since(startTime)
	
	var allResults []TestResult
	for result := range results {
		allResults = append(allResults, result)
	}
	
	percentileCalc := &PercentileCalculator{}
	percentiles := percentileCalc.Calculate(allResults)
	
	if config.Reporting.ShowCharts {
		dashboard := NewDashboard(config.Reporting.ChartWidth)
		dashboard.GenerateReport(allResults, testDuration, percentiles, sampler.CircuitBreaker.GetState())
	}
	
	if config.Reporting.GenerateHTML {
		htmlGen := NewHTMLReportGenerator(config)
		if err := htmlGen.Generate(allResults, testDuration, percentiles); err != nil {
			fmt.Printf("\n❌ Failed to generate HTML report: %v\n", err)
		} else {
			fmt.Printf("\n📄 HTML Report: %s\n", config.Reporting.HTMLReportFile)
		}
	}
	
	if config.Reporting.SaveResults {
		jsonData, _ := json.MarshalIndent(allResults, "", "  ")
		os.WriteFile(config.Reporting.ResultsFile, jsonData, 0644)
		fmt.Printf("💾 JSON Results: %s\n", config.Reporting.ResultsFile)
	}
	
	fmt.Println("\n🎉 Test completed!")
}