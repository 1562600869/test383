package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"test383/internal/analyzer"
	"test383/internal/checks"
	"test383/internal/dependency"
	"test383/internal/reporter"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	switch command {
	case "analyze":
		runAnalyze()
	case "graph":
		runGraph()
	default:
		fmt.Printf("未知命令: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func runAnalyze() {
	analyzeCmd := flag.NewFlagSet("analyze", flag.ExitOnError)
	filePath := analyzeCmd.String("file", "", "要分析的配置文件路径 (YAML)")
	outputFormat := analyzeCmd.String("output", "text", "输出格式: text, json")
	showDiff := analyzeCmd.Bool("diff", true, "是否显示优化建议的diff")

	err := analyzeCmd.Parse(os.Args[2:])
	if err != nil {
		fmt.Printf("解析参数失败: %v\n", err)
		os.Exit(1)
	}

	if *filePath == "" {
		fmt.Println("错误: 必须指定 --file 参数")
		analyzeCmd.Usage()
		os.Exit(1)
	}

	absPath, err := filepath.Abs(*filePath)
	if err != nil {
		fmt.Printf("解析文件路径失败: %v\n", err)
		os.Exit(1)
	}

	fileInfo, err := os.Stat(absPath)
	if err != nil {
		fmt.Printf("无法访问文件: %v\n", err)
		os.Exit(1)
	}

	if fileInfo.IsDir() {
		fmt.Println("错误: 指定的路径是目录，需要文件")
		os.Exit(1)
	}

	content, err := os.ReadFile(absPath)
	if err != nil {
		fmt.Printf("读取文件失败: %v\n", err)
		os.Exit(1)
	}

	configType := detectConfigType(absPath, content)
	fmt.Printf("正在分析 %s 配置文件: %s\n\n", configType, absPath)

	if configType == "Kubernetes" {
		resources, err := analyzer.ParseKubernetesResources(content, filepath.Base(absPath))
		if err != nil {
			fmt.Printf("解析Kubernetes配置失败: %v\n", err)
			os.Exit(1)
		}
		results := checks.CheckAllResources(resources)
		reporter.PrintK8sReport(resources, results, *showDiff, *outputFormat)
	} else if configType == "Docker Compose" {
		composeConfig, err := analyzer.ParseDockerCompose(content, filepath.Base(absPath))
		if err != nil {
			fmt.Printf("解析Docker Compose配置失败: %v\n", err)
			os.Exit(1)
		}
		results := checks.CheckDockerCompose(composeConfig)
		reporter.PrintComposeReport(results, *showDiff, *outputFormat)
	} else {
		fmt.Println("错误: 无法识别的配置文件类型")
		os.Exit(1)
	}
}

func runGraph() {
	graphCmd := flag.NewFlagSet("graph", flag.ExitOnError)
	filePath := graphCmd.String("file", "", "要分析的Kubernetes配置文件路径")
	composeMode := graphCmd.Bool("compose", false, "分析Docker Compose依赖图")

	err := graphCmd.Parse(os.Args[2:])
	if err != nil {
		fmt.Printf("解析参数失败: %v\n", err)
		os.Exit(1)
	}

	if *filePath == "" {
		fmt.Println("错误: 必须指定 --file 参数")
		graphCmd.Usage()
		os.Exit(1)
	}

	absPath, err := filepath.Abs(*filePath)
	if err != nil {
		fmt.Printf("解析文件路径失败: %v\n", err)
		os.Exit(1)
	}

	content, err := os.ReadFile(absPath)
	if err != nil {
		fmt.Printf("读取文件失败: %v\n", err)
		os.Exit(1)
	}

	if *composeMode {
		composeConfig, err := analyzer.ParseDockerCompose(content, filepath.Base(absPath))
		if err != nil {
			fmt.Printf("解析Docker Compose配置失败: %v\n", err)
			os.Exit(1)
		}
		graph := dependency.BuildDockerComposeDependencyGraph(composeConfig)
		fmt.Println(graph.GenerateASCIIGraph())
	} else {
		resources, err := analyzer.ParseKubernetesResources(content, filepath.Base(absPath))
		if err != nil {
			fmt.Printf("解析Kubernetes配置失败: %v\n", err)
			os.Exit(1)
		}
		graph := dependency.BuildK8sDependencyGraph(resources)
		fmt.Println(graph.GenerateASCIIGraph())
	}
}

func detectConfigType(path string, content []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".yaml" || ext == ".yml" {
		lowerContent := strings.ToLower(string(content))
		if strings.Contains(lowerContent, "apiversion:") && strings.Contains(lowerContent, "kind:") {
			return "Kubernetes"
		}
		if strings.Contains(lowerContent, "services:") {
			return "Docker Compose"
		}
		if strings.Contains(lowerContent, "apiversion:") {
			return "Kubernetes"
		}
	}
	return "未知"
}

func printUsage() {
	fmt.Println("容器编排配置分析与优化工具 - ConfigLint")
	fmt.Println()
	fmt.Println("用法:")
	fmt.Println("  go run main.go <command> [options]")
	fmt.Println()
	fmt.Println("命令:")
	fmt.Println("  analyze    分析配置文件并给出优化建议")
	fmt.Println("  graph      生成资源依赖图 (K8s或Docker Compose)")
	fmt.Println()
	fmt.Println("Analyze选项:")
	fmt.Println("  --file string     要分析的配置文件路径 (必填)")
	fmt.Println("  --output string   输出格式: text, json (默认: text)")
	fmt.Println("  --diff            是否显示优化建议的diff (默认: true)")
	fmt.Println()
	fmt.Println("Graph选项:")
	fmt.Println("  --file string     要分析的配置文件路径 (必填)")
	fmt.Println("  --compose         分析Docker Compose依赖图")
	fmt.Println()
	fmt.Println("示例:")
	fmt.Println("  go run main.go analyze --file test-k8s.yaml")
	fmt.Println("  go run main.go analyze --file docker-compose.yaml --output json")
	fmt.Println("  go run main.go graph --file test-k8s.yaml")
	fmt.Println("  go run main.go graph --file docker-compose.yaml --compose")
	fmt.Println()
}
