// ULTIMATE COMPLETE GRAPHQL SAMPLER - ENHANCED EDITION
// All Features + HTML Reports + Percentiles + Retry Logic + Live Dashboard
// =========================================================================

package main

import (
	"bytes"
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
	
	"gopkg.in/yaml.v2"
)

// Define Assertion as a named type
type Assertion struct {
	Path     string      `yaml:"path"`
	Expected interface{} `yaml:"expected"`
	Contains string      `yaml:"contains"`
}

// Enhanced Configuration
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
		ShowProgress   bool   `yaml:"show_progress"`
		SaveResults    bool   `yaml:"save_results"`
		ResultsFile    string `yaml:"results_file"`
		GenerateHTML   bool   `yaml:"generate_html"`
		HTMLReportFile string `yaml:"html_report_file"`
		ShowCharts     bool   `yaml:"show_charts"`
		ChartWidth     int    `yaml:"chart_width"`
		ShowPercentiles bool  `yaml:"show_percentiles"`
		LiveDashboard   bool  `yaml:"live_dashboard"`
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
}

// Live Progress Tracker
type LiveProgressTracker struct {
	totalTests    int32
	completedTests int32
	passedTests   int32
	failedTests   int32
	startTime     time.Time
	mu            sync.Mutex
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
	
	// Progress bar
	barWidth := 40
	filledWidth := int(percentage * float64(barWidth) / 100)
	bar := strings.Repeat("█", filledWidth) + strings.Repeat("░", barWidth-filledWidth)
	
	fmt.Printf("\r🚀 Progress: [%s] %.1f%% | ✅ %d | ❌ %d | ⏱️ %v | ETA: %v   ",
		bar, percentage, passed, failed, elapsed.Round(time.Second), eta.Round(time.Second))
}

// Percentile Calculator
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
	
	percentiles := map[string]time.Duration{
		"P50":  pc.percentile(times, 50),
		"P75":  pc.percentile(times, 75),
		"P90":  pc.percentile(times, 90),
		"P95":  pc.percentile(times, 95),
		"P99":  pc.percentile(times, 99),
		"Min":  times[0],
		"Max":  times[len(times)-1],
	}
	
	return percentiles
}

func (pc *PercentileCalculator) percentile(sortedTimes []time.Duration, p float64) time.Duration {
	if len(sortedTimes) == 0 {
		return 0
	}
	index := int(math.Ceil(float64(len(sortedTimes)) * p / 100)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sortedTimes) {
		index = len(sortedTimes) - 1
	}
	return sortedTimes[index]
}

// HTML Report Generator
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
    <title>GraphQL Performance Test Report - %s</title>
    <script src="https://cdn.jsdelivr.net/npm/chart.js"></script>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { 
            font-family: 'Segoe UI', Tahoma, Geneva, Verdana, sans-serif;
            background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
            padding: 20px;
            color: #333;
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
        .header p { font-size: 1.2em; opacity: 0.9; }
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
            letter-spacing: 1px;
        }
        .charts-section {
            padding: 40px;
        }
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
        .percentiles-table tr:hover {
            background: #f8f9fa;
        }
        .success { color: #28a745; }
        .failure { color: #dc3545; }
        .footer {
            text-align: center;
            padding: 20px;
            background: #f8f9fa;
            color: #666;
            font-size: 0.9em;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🚀 GraphQL Performance Test Report</h1>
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
                <div class="stat-label">Avg Response Time</div>
                <div class="stat-value">%v</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Total Duration</div>
                <div class="stat-value">%v</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Passed Tests</div>
                <div class="stat-value success">%d</div>
            </div>
            <div class="stat-card">
                <div class="stat-label">Failed Tests</div>
                <div class="stat-value failure">%d</div>
            </div>
        </div>
        
        <div class="charts-section">
            <div class="chart-container">
                <div class="chart-title">📊 Pass/Fail Distribution</div>
                <canvas id="passFailChart" height="100"></canvas>
            </div>
            
            <div class="chart-container">
                <div class="chart-title">⏱️ Response Time Over Tests</div>
                <canvas id="responseTimeChart" height="100"></canvas>
            </div>
            
            <div class="chart-container">
                <div class="chart-title">📈 Percentile Analysis</div>
                <table class="percentiles-table">
                    <thead>
                        <tr>
                            <th>Percentile</th>
                            <th>Response Time</th>
                        </tr>
                    </thead>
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
        
        <div class="footer">
            Generated by Ultimate GraphQL Performance Tester | %s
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
            options: {
                responsive: true,
                plugins: {
                    legend: { position: 'bottom' }
                }
            }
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
                plugins: {
                    legend: { display: false }
                },
                scales: {
                    y: {
                        beginAtZero: true,
                        title: { display: true, text: 'Milliseconds' }
                    },
                    x: {
                        title: { display: true, text: 'Test Number' }
                    }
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
		passed,
		failed,
		percentiles["Min"],
		percentiles["P50"],
		percentiles["P75"],
		percentiles["P90"],
		percentiles["P95"],
		percentiles["P99"],
		percentiles["Max"],
		time.Now().Format("2006-01-02 15:04:05"),
		passed,
		failed,
		totalTests,
		responseTimeData,
	)
	
	return html
}

// Retry Handler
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

// Query Validator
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
	
	if !strings.HasPrefix(cleanQuery, "query") && !strings.HasPrefix(cleanQuery, "mutation") {
		errors = append(errors, "Query must start with 'query' or 'mutation'")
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

// Variable Substitutor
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

// Threshold Checker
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

// Assertion Validator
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

// Pretty Dashboard
type PrettyDashboard struct {
	ChartWidth int
	Colors     map[string]string
}

func NewPrettyDashboard(width int) *PrettyDashboard {
	if width == 0 {
		width = 50
	}
	return &PrettyDashboard{
		ChartWidth: width,
		Colors: map[string]string{
			"bar":     "█",
			"partial": "▓",
			"light":   "░",
		},
	}
}

func (pd *PrettyDashboard) GenerateTerminalDashboard(results []TestResult, testDuration time.Duration, percentiles map[string]time.Duration) {
	fmt.Println("\n\n" + strings.Repeat("=", 60))
	fmt.Println("📊 PERFORMANCE DASHBOARD")
	fmt.Println(strings.Repeat("=", 60))
	
	pd.showOverview(results, testDuration)
	pd.showPerformanceCharts(results)
	pd.showPercentiles(percentiles)
	pd.showResponseTimeDistribution(results)
	pd.showTimelineAnalysis(results, testDuration)
	pd.showRobotPerformance(results)
	pd.showRetryAnalysis(results)
	pd.showRecommendations(results)
	
	fmt.Println(strings.Repeat("=", 60))
}

func (pd *PrettyDashboard) showOverview(results []TestResult, testDuration time.Duration) {
	fmt.Println("\n📋 TEST OVERVIEW")
	fmt.Println(strings.Repeat("-", 30))
	
	totalTests := len(results)
	successful := 0
	passed := 0
	totalResponseTime := time.Duration(0)
	totalDataTransfer := 0
	
	for _, result := range results {
		if result.Success {
			successful++
		}
		if result.Passed {
			passed++
		}
		totalResponseTime += result.ResponseTime
		totalDataTransfer += result.ResponseSize
	}
	
	successRate := float64(successful) / float64(totalTests) * 100
	passRate := float64(passed) / float64(totalTests) * 100
	avgResponseTime := totalResponseTime / time.Duration(totalTests)
	throughput := float64(totalTests) / testDuration.Seconds()
	
	fmt.Printf("🎯 Total Tests:      %d\n", totalTests)
	fmt.Printf("✅ Success Rate:     %.1f%% (%d/%d)\n", successRate, successful, totalTests)
	fmt.Printf("🏆 Pass Rate:        %.1f%% (%d/%d)\n", passRate, passed, totalTests)
	fmt.Printf("⏱️  Avg Response:     %v\n", avgResponseTime)
	fmt.Printf("🚀 Throughput:       %.2f tests/sec\n", throughput)
	fmt.Printf("📦 Data Transfer:    %d bytes\n", totalDataTransfer)
	fmt.Printf("⏲️  Total Duration:   %v\n", testDuration)
}

func (pd *PrettyDashboard) showPerformanceCharts(results []TestResult) {
	fmt.Println("\n📊 PERFORMANCE CHARTS")
	fmt.Println(strings.Repeat("-", 30))
	
	successful := 0
	passed := 0
	for _, result := range results {
		if result.Success {
			successful++
		}
		if result.Passed {
			passed++
		}
	}
	
	successRate := float64(successful) / float64(len(results)) * 100
	passRate := float64(passed) / float64(len(results)) * 100
	
	fmt.Printf("\n🎯 Success Rate: %.1f%%\n", successRate)
	pd.drawProgressBar("Success", successRate, 100)
	
	fmt.Printf("\n🏆 Pass Rate: %.1f%%\n", passRate)
	pd.drawProgressBar("Pass", passRate, 100)
	
	overallScore := (successRate + passRate) / 2
	fmt.Printf("\n🌟 Overall Score: %.1f/100\n", overallScore)
	
	rating := ""
	emoji := ""
	switch {
	case overallScore >= 90:
		rating = "EXCELLENT"
		emoji = "🏆"
	case overallScore >= 80:
		rating = "GOOD"
		emoji = "👍"
	case overallScore >= 70:
		rating = "FAIR"
		emoji = "👌"
	default:
		rating = "NEEDS IMPROVEMENT"
		emoji = "⚠️"
	}
	fmt.Printf("Rating: %s %s\n", emoji, rating)
}

func (pd *PrettyDashboard) drawProgressBar(label string, value, maxValue float64) {
	percentage := (value / maxValue) * 100
	filledWidth := int(percentage * float64(pd.ChartWidth) / 100)
	
	fmt.Printf("%s: [", label)
	for i := 0; i < filledWidth; i++ {
		fmt.Print(pd.Colors["bar"])
	}
	for i := filledWidth; i < pd.ChartWidth; i++ {
		fmt.Print(pd.Colors["light"])
	}
	fmt.Printf("] %.1f%%\n", percentage)
}

func (pd *PrettyDashboard) showPercentiles(percentiles map[string]time.Duration) {
	fmt.Println("\n📈 PERCENTILE ANALYSIS")
	fmt.Println(strings.Repeat("-", 30))
	
	fmt.Printf("Min:  %v\n", percentiles["Min"])
	fmt.Printf("P50:  %v (Median)\n", percentiles["P50"])
	fmt.Printf("P75:  %v\n", percentiles["P75"])
	fmt.Printf("P90:  %v\n", percentiles["P90"])
	fmt.Printf("P95:  %v\n", percentiles["P95"])
	fmt.Printf("P99:  %v\n", percentiles["P99"])
	fmt.Printf("Max:  %v\n", percentiles["Max"])
}

func (pd *PrettyDashboard) showResponseTimeDistribution(results []TestResult) {
	fmt.Println("\n⏱️  Response Time Distribution:")
	
	buckets := map[string]int{
		"0-100ms":   0,
		"100-500ms": 0,
		"500ms-1s":  0,
		"1s-2s":     0,
		"2s+":       0,
	}
	
	for _, result := range results {
		ms := result.ResponseTime.Milliseconds()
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
	
	bucketOrder := []string{"0-100ms", "100-500ms", "500ms-1s", "1s-2s", "2s+"}
	for _, bucket := range bucketOrder {
		count := buckets[bucket]
		if maxCount > 0 {
			percentage := float64(count) / float64(maxCount) * 100
			barWidth := int(percentage * 20 / 100)
			
			fmt.Printf("  %-10s ", bucket)
			for i := 0; i < barWidth; i++ {
				fmt.Print("▓")
			}
			for i := barWidth; i < 20; i++ {
				fmt.Print("░")
			}
			fmt.Printf(" %d tests\n", count)
		}
	}
}

func (pd *PrettyDashboard) showTimelineAnalysis(results []TestResult, testDuration time.Duration) {
	fmt.Println("\n📈 PERFORMANCE TIMELINE")
	fmt.Println(strings.Repeat("-", 30))
	
	if len(results) == 0 {
		return
	}
	
	bucketCount := 5
	bucketDuration := testDuration / time.Duration(bucketCount)
	buckets := make([][]TestResult, bucketCount)
	
	startTime := results[0].Timestamp
	for _, result := range results {
		timeSinceStart := result.Timestamp.Sub(startTime)
		bucketIndex := int(timeSinceStart / bucketDuration)
		if bucketIndex >= bucketCount {
			bucketIndex = bucketCount - 1
		}
		buckets[bucketIndex] = append(buckets[bucketIndex], result)
	}
	
	fmt.Println("Time Period  | Avg Response | Pass Rate | Tests")
	fmt.Println(strings.Repeat("-", 50))
	
	for i, bucket := range buckets {
		if len(bucket) == 0 {
			continue
		}
		
		passed := 0
		totalResponseTime := time.Duration(0)
		for _, result := range bucket {
			if result.Passed {
				passed++
			}
			totalResponseTime += result.ResponseTime
		}
		
		avgResponseTime := totalResponseTime / time.Duration(len(bucket))
		passRate := float64(passed) / float64(len(bucket)) * 100
		
		startSeconds := i * int(bucketDuration.Seconds())
		endSeconds := (i + 1) * int(bucketDuration.Seconds())
		
		fmt.Printf("%2ds-%2ds     | %9v | %6.1f%% | %5d\n",
			startSeconds, endSeconds, avgResponseTime, passRate, len(bucket))
	}
}

func (pd *PrettyDashboard) showRobotPerformance(results []TestResult) {
	fmt.Println("\n🤖 ROBOT PERFORMANCE")
	fmt.Println(strings.Repeat("-", 30))
	
	robotStats := make(map[int]struct {
		passed            int
		total             int
		totalResponseTime time.Duration
	})
	
	for _, result := range results {
		stats := robotStats[result.RobotID]
		stats.total++
		stats.totalResponseTime += result.ResponseTime
		if result.Passed {
			stats.passed++
		}
		robotStats[result.RobotID] = stats
	}
	
	fmt.Println("Robot | Pass Rate | Avg Response | Tests")
	fmt.Println(strings.Repeat("-", 40))
	
	for robotID, stats := range robotStats {
		passRate := float64(stats.passed) / float64(stats.total) * 100
		avgResponseTime := stats.totalResponseTime / time.Duration(stats.total)
		fmt.Printf("  #%d  |  %5.1f%%  | %9v | %5d\n",
			robotID, passRate, avgResponseTime, stats.total)
	}
}

func (pd *PrettyDashboard) showRetryAnalysis(results []TestResult) {
	fmt.Println("\n🔄 RETRY ANALYSIS")
	fmt.Println(strings.Repeat("-", 30))
	
	retriedTests := 0
	totalAttempts := 0
	maxAttempts := 0
	
	for _, result := range results {
		totalAttempts += result.Attempts
		if result.Attempts > 1 {
			retriedTests++
		}
		if result.Attempts > maxAttempts {
			maxAttempts = result.Attempts
		}
	}
	
	if retriedTests > 0 {
		retryRate := float64(retriedTests) / float64(len(results)) * 100
		avgAttempts := float64(totalAttempts) / float64(len(results))
		
		fmt.Printf("Tests with Retries:  %d (%.1f%%)\n", retriedTests, retryRate)
		fmt.Printf("Avg Attempts:        %.2f\n", avgAttempts)
		fmt.Printf("Max Attempts:        %d\n", maxAttempts)
	} else {
		fmt.Println("No retries were needed - excellent!")
	}
}

func (pd *PrettyDashboard) showRecommendations(results []TestResult) {
	fmt.Println("\n💡 RECOMMENDATIONS")
	fmt.Println(strings.Repeat("-", 30))
	
	passed := 0
	totalResponseTime := time.Duration(0)
	slowCount := 0
	retriedTests := 0
	
	for _, result := range results {
		if result.Passed {
			passed++
		}
		totalResponseTime += result.ResponseTime
		if result.ResponseTime > 1*time.Second {
			slowCount++
		}
		if result.Attempts > 1 {
			retriedTests++
		}
	}
	
	passRate := float64(passed) / float64(len(results)) * 100
	avgResponseTime := totalResponseTime / time.Duration(len(results))
	
	if passRate < 95 {
		fmt.Println("⚠️  Pass rate below 95% - Review failed test reasons")
	}
	if avgResponseTime > 500*time.Millisecond {
		fmt.Println("🐌 Average response time high - Consider optimization")
	}
	if slowCount > len(results)/10 {
		fmt.Println("⏰ Many slow responses - Check server capacity")
	}
	if retriedTests > len(results)/20 {
		fmt.Println("🔄 High retry rate - Check network stability")
	}
	if passRate >= 95 && avgResponseTime < 500*time.Millisecond {
		fmt.Println("🎉 Excellent performance! Consider stress testing")
	}
}

// Main Sampler
type UltimateGraphQLSampler struct {
	Config              TestConfig
	Validator           *QueryValidator
	VariableSubstitutor *VariableSubstitutor
	ThresholdChecker    *ThresholdChecker
	AssertionValidator  *AssertionValidator
	RetryHandler        *RetryHandler
}

func NewUltimateGraphQLSampler(config TestConfig) (*UltimateGraphQLSampler, error) {
	thresholdChecker, _ := NewThresholdChecker(
		config.Thresholds.MaxResponseTime,
		config.Thresholds.MinSuccessRate,
	)
	
	return &UltimateGraphQLSampler{
		Config:              config,
		Validator:           NewQueryValidator(),
		VariableSubstitutor: NewVariableSubstitutor(config.Variables),
		ThresholdChecker:    thresholdChecker,
		AssertionValidator:  NewAssertionValidator(config),
		RetryHandler:        NewRetryHandler(config),
	}, nil
}

func (s *UltimateGraphQLSampler) DoTest(robotID int) TestResult {
	return s.RetryHandler.ExecuteWithRetry(func() (TestResult, error) {
		return s.executeTest(robotID)
	})
}

func (s *UltimateGraphQLSampler) executeTest(robotID int) (TestResult, error) {
	startTime := time.Now()
	result := TestResult{
		TestName:  s.Config.TestName,
		RobotID:   robotID,
		Timestamp: startTime,
	}
	
	valid, errors := s.Validator.ValidateQuery(s.Config.Target.Query)
	if !valid {
		result.Success = false
		result.ErrorMessage = "Validation failed: " + strings.Join(errors, "; ")
		result.ResponseTime = time.Since(startTime)
		s.ThresholdChecker.CheckResult(&result)
		return result, fmt.Errorf("validation failed")
	}
	
	finalQuery := s.VariableSubstitutor.SubstituteVariables(s.Config.Target.Query)
	
	requestBody := map[string]interface{}{"query": finalQuery}
	jsonData, _ := json.Marshal(requestBody)
	
	request, err := http.NewRequest("POST", s.Config.Target.URL, bytes.NewBuffer(jsonData))
	if err != nil {
		result.Success = false
		result.ErrorMessage = err.Error()
		result.ResponseTime = time.Since(startTime)
		s.ThresholdChecker.CheckResult(&result)
		return result, err
	}
	
	request.Header.Set("Content-Type", "application/json")
	for key, value := range s.Config.Target.Headers {
		request.Header.Set(key, value)
	}
	
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		result.Success = false
		result.ErrorMessage = err.Error()
		result.ResponseTime = time.Since(startTime)
		s.ThresholdChecker.CheckResult(&result)
		return result, err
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
	
	return result, nil
}

func main() {
	fmt.Println("🚀 ULTIMATE GraphQL Performance Tester - ENHANCED EDITION")
	fmt.Println("   HTML Reports + Percentiles + Retry Logic + Live Dashboard!")
	
	if len(os.Args) < 2 {
		fmt.Println("❌ Usage: go run main.go <config.yaml>")
		return
	}
	
	data, _ := os.ReadFile(os.Args[1])
	var config TestConfig
	yaml.Unmarshal(data, &config)
	
	sampler, _ := NewUltimateGraphQLSampler(config)
	
	fmt.Println("\n🔍 Validating query...")
	valid, errors := sampler.Validator.ValidateQuery(config.Target.Query)
	if !valid {
		fmt.Println("❌ Validation failed:")
		for _, err := range errors {
			fmt.Println("  ", err)
		}
		return
	}
	fmt.Println("✅ Query validated!")
	
	if config.Retry.Enabled {
		fmt.Printf("🔄 Retry enabled: Max %d attempts with exponential backoff\n", config.Retry.MaxAttempts)
	}
	
	fmt.Printf("\n🚀 Starting with %d robots...\n", config.Load.Robots)
	
	totalTests := config.Load.Robots * config.Load.TestsPerRobot
	
	var progressTracker *LiveProgressTracker
	if config.Reporting.LiveDashboard {
		progressTracker = NewLiveProgressTracker(totalTests)
		fmt.Println()
	}
	
	startTime := time.Now()
	results := make(chan TestResult, totalTests)
	var wg sync.WaitGroup
	
	for robotID := 1; robotID <= config.Load.Robots; robotID++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < config.Load.TestsPerRobot; i++ {
				result := sampler.DoTest(id)
				results <- result
				
				if config.Reporting.LiveDashboard && progressTracker != nil {
					progressTracker.UpdateProgress(result.Passed)
					progressTracker.DisplayLive()
				} else if config.Reporting.ShowProgress {
					if result.Passed {
						fmt.Printf("✅ Robot #%d: PASSED in %v", id, result.ResponseTime)
						if result.Attempts > 1 {
							fmt.Printf(" (attempt %d)", result.Attempts)
						}
						fmt.Println()
					} else {
						fmt.Printf("❌ Robot #%d: FAILED - %s", id, result.FailureReason)
						if result.Attempts > 1 {
							fmt.Printf(" (after %d attempts)", result.Attempts)
						}
						fmt.Println()
					}
				}
				
				time.Sleep(time.Duration(config.Load.DelayBetweenTests) * time.Millisecond)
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
		dashboard := NewPrettyDashboard(config.Reporting.ChartWidth)
		dashboard.GenerateTerminalDashboard(allResults, testDuration, percentiles)
	}
	
	if config.Reporting.GenerateHTML {
		htmlGen := NewHTMLReportGenerator(config)
		err := htmlGen.Generate(allResults, testDuration, percentiles)
		if err != nil {
			fmt.Printf("\n❌ Failed to generate HTML report: %v\n", err)
		} else {
			fmt.Printf("\n📄 HTML Report saved: %s\n", config.Reporting.HTMLReportFile)
		}
	}
	
	if config.Reporting.SaveResults {
		jsonData, _ := json.MarshalIndent(allResults, "", "  ")
		os.WriteFile(config.Reporting.ResultsFile, jsonData, 0644)
		fmt.Printf("💾 JSON Results saved: %s\n", config.Reporting.ResultsFile)
	}
	
	fmt.Println("\n🎉 Test completed!")
}