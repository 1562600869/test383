package reporter

import (
	"encoding/json"
	"fmt"
	"strings"

	"test383/internal/analyzer"
	"test383/internal/checks"
	"test383/internal/suggest"
)

type Report struct {
	ConfigType   string                `json:"configType"`
	Results      []checks.CheckResult  `json:"results"`
	Suggestions  []suggest.Suggestion  `json:"suggestions,omitempty"`
	Summary      Summary               `json:"summary"`
}

type Summary struct {
	Total     int            `json:"total"`
	Critical  int            `json:"critical"`
	High      int            `json:"high"`
	Medium    int            `json:"medium"`
	Low       int            `json:"low"`
	Info      int            `json:"info"`
}

func PrintReport(results []checks.CheckResult, showDiff bool, outputFormat string) {
	summary := calculateSummary(results)
	
	if outputFormat == "json" {
		printJSONReport(results, summary)
	} else {
		printSummary(summary)
		fmt.Println()
		printResults(results)
	}
}

func PrintK8sReport(resources []analyzer.Resource, results []checks.CheckResult, showDiff bool, outputFormat string) {
	summary := calculateSummary(results)
	var suggestions []suggest.Suggestion
	
	if showDiff {
		for _, resource := range resources {
			sugg := suggest.GenerateSuggestions(resource, results)
			suggestions = append(suggestions, sugg...)
		}
	}
	
	if outputFormat == "json" {
		report := Report{
			ConfigType:  "Kubernetes",
			Results:     results,
			Suggestions: suggestions,
			Summary:     summary,
		}
		data, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(data))
	} else {
		fmt.Println("=== Kubernetes 配置分析报告 ===")
		fmt.Println()
		printSummary(summary)
		fmt.Println()
		printResults(results)
		if showDiff && len(suggestions) > 0 {
			fmt.Println()
			fmt.Println("=== 优化建议 ===")
			fmt.Println(suggest.FormatSuggestions(suggestions))
		}
	}
}

func PrintComposeReport(results []checks.CheckResult, showDiff bool, outputFormat string) {
	summary := calculateSummary(results)
	
	if outputFormat == "json" {
		report := Report{
			ConfigType: "Docker Compose",
			Results:    results,
			Summary:    summary,
		}
		data, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(data))
	} else {
		fmt.Println("=== Docker Compose 配置分析报告 ===")
		fmt.Println()
		printSummary(summary)
		fmt.Println()
		printResults(results)
	}
}

func calculateSummary(results []checks.CheckResult) Summary {
	summary := Summary{
		Total: len(results),
	}
	
	for _, r := range results {
		switch r.Severity {
		case checks.SeverityCritical:
			summary.Critical++
		case checks.SeverityHigh:
			summary.High++
		case checks.SeverityMedium:
			summary.Medium++
		case checks.SeverityLow:
			summary.Low++
		case checks.SeverityInfo:
			summary.Info++
		}
	}
	
	return summary
}

func printSummary(summary Summary) {
	fmt.Println("📊 检查摘要:")
	fmt.Printf("  总计: %d 个问题\n", summary.Total)
	if summary.Critical > 0 {
		fmt.Printf("  🔴 严重: %d\n", summary.Critical)
	}
	if summary.High > 0 {
		fmt.Printf("  🟠 高危: %d\n", summary.High)
	}
	if summary.Medium > 0 {
		fmt.Printf("  🟡 中危: %d\n", summary.Medium)
	}
	if summary.Low > 0 {
		fmt.Printf("  🔵 低危: %d\n", summary.Low)
	}
	if summary.Info > 0 {
		fmt.Printf("  ℹ️  提示: %d\n", summary.Info)
	}
}

func printResults(results []checks.CheckResult) {
	if len(results) == 0 {
		fmt.Println("✅ 未发现任何问题！")
		return
	}
	
	groups := groupByResource(results)
	
	for resourceKey, resourceResults := range groups {
		fmt.Printf("\n📦 %s\n", resourceKey)
		fmt.Println(strings.Repeat("-", 60))
		
		for _, r := range resourceResults {
			var icon string
			switch r.Severity {
			case checks.SeverityCritical:
				icon = "🔴"
			case checks.SeverityHigh:
				icon = "🟠"
			case checks.SeverityMedium:
				icon = "🟡"
			case checks.SeverityLow:
				icon = "🔵"
			case checks.SeverityInfo:
				icon = "ℹ️"
			}
			
			fmt.Printf("  %s [%s] %s\n", icon, r.Severity, r.CheckName)
			fmt.Printf("     描述: %s\n", r.Message)
			fmt.Printf("     建议: %s\n", r.Suggestion)
			fmt.Printf("     路径: %s\n", r.Path)
			if r.Container != "" {
				fmt.Printf("     容器: %s\n", r.Container)
			}
			fmt.Println()
		}
	}
}

func groupByResource(results []checks.CheckResult) map[string][]checks.CheckResult {
	groups := make(map[string][]checks.CheckResult)
	
	for _, r := range results {
		key := fmt.Sprintf("%s/%s", r.ResourceType, r.ResourceName)
		if r.ResourceType == "DockerCompose" {
			key = fmt.Sprintf("Service/%s", r.ResourceName)
		}
		groups[key] = append(groups[key], r)
	}
	
	return groups
}

func printJSONReport(results []checks.CheckResult, summary Summary) {
	report := Report{
		Results: results,
		Summary: summary,
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(data))
}
