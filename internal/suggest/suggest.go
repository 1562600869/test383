package suggest

import (
	"encoding/base64"
	"fmt"
	"strings"

	"test383/internal/analyzer"
	"test383/internal/checks"
	"test383/internal/yaml"
)

type Suggestion struct {
	CheckName   string
	Severity    checks.Severity
	Description string
	Original    string
	Modified    string
	Diff        string
	Path        string
}

func GenerateSuggestions(resource analyzer.Resource, results []checks.CheckResult) []Suggestion {
	var suggestions []Suggestion

	for _, result := range results {
		if result.ResourceName != resource.Name || result.ResourceType != string(resource.Type) {
			continue
		}

		suggestion := generateSuggestion(resource, result)
		if suggestion != nil {
			suggestions = append(suggestions, *suggestion)
		}
	}

	return suggestions
}

func generateSuggestion(resource analyzer.Resource, result checks.CheckResult) *Suggestion {
	originalYAML := yaml.Marshal(resource.Raw)

	modifiedResource := resource.Raw
	var modified bool

	switch result.CheckName {
	case "资源限制未设置":
		modified = addResourceLimits(modifiedResource, result.Container)
	case "CPU限制未设置":
		modified = addCPULimit(modifiedResource, result.Container)
	case "内存限制未设置":
		modified = addMemoryLimit(modifiedResource, result.Container)
	case "CPU请求未设置":
		modified = addCPURequest(modifiedResource, result.Container)
	case "内存请求未设置":
		modified = addMemoryRequest(modifiedResource, result.Container)
	case "镜像标签不明确":
		modified = fixImageTag(modifiedResource, result.Container)
	case "缺少liveness probe":
		modified = addLivenessProbe(modifiedResource, result.Container)
	case "缺少readiness probe":
		modified = addReadinessProbe(modifiedResource, result.Container)
	case "缺少安全上下文":
		modified = addSecurityContext(modifiedResource, result.Container)
	case "可能以root运行":
		modified = fixRunAsUser(modifiedResource, result.Container)
	case "以root用户运行":
		modified = fixRunAsUser(modifiedResource, result.Container)
	case "允许特权升级":
		modified = fixPrivilegeEscalation(modifiedResource, result.Container)
	case "特权模式":
		modified = removePrivileged(modifiedResource, result.Container)
	case "单副本部署":
		modified = increaseReplicas(modifiedResource)
	case "副本数未设置":
		modified = setReplicas(modifiedResource)
	case "Secret数据未Base64编码":
		modified = encodeSecretData(modifiedResource, result.Path)
	case "Secret疑似明文":
		modified = encodeSecretData(modifiedResource, result.Path)
	case "fsGroup使用root组":
		modified = fixFSGroup(modifiedResource)
	}

	if !modified {
		return nil
	}

	modifiedYAML := yaml.Marshal(modifiedResource)
	diff := generateDiff(originalYAML, modifiedYAML)

	return &Suggestion{
		CheckName:   result.CheckName,
		Severity:    result.Severity,
		Description: result.Message + "\n建议: " + result.Suggestion,
		Original:    originalYAML,
		Modified:    modifiedYAML,
		Diff:        diff,
		Path:        result.Path,
	}
}

func getContainerSpec(resource yaml.Map, containerName string) (yaml.Map, bool) {
	spec, ok := resource.GetMap("spec")
	if !ok {
		return nil, false
	}
	template, ok := spec.GetMap("template")
	if !ok {
		return nil, false
	}
	podSpec, ok := template.GetMap("spec")
	if !ok {
		return nil, false
	}
	containers, ok := podSpec.GetList("containers")
	if !ok {
		return nil, false
	}

	for _, c := range containers {
		cm, ok := c.(yaml.Map)
		if !ok {
			continue
		}
		name, _ := cm.GetString("name")
		if name == containerName {
			return cm, true
		}
	}
	return nil, false
}

func addResourceLimits(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	if _, exists := container["resources"]; exists {
		return false
	}

	container["resources"] = yaml.Map{
		"limits": yaml.Map{
			"cpu":    "500m",
			"memory": "256Mi",
		},
		"requests": yaml.Map{
			"cpu":    "100m",
			"memory": "128Mi",
		},
	}
	return true
}

func addCPULimit(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	resources, ok := container.GetMap("resources")
	if !ok {
		resources = make(yaml.Map)
		container["resources"] = resources
	}

	limits, ok := resources.GetMap("limits")
	if !ok {
		limits = make(yaml.Map)
		resources["limits"] = limits
	}

	if _, exists := limits["cpu"]; exists {
		return false
	}

	limits["cpu"] = "500m"
	return true
}

func addMemoryLimit(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	resources, ok := container.GetMap("resources")
	if !ok {
		resources = make(yaml.Map)
		container["resources"] = resources
	}

	limits, ok := resources.GetMap("limits")
	if !ok {
		limits = make(yaml.Map)
		resources["limits"] = limits
	}

	if _, exists := limits["memory"]; exists {
		return false
	}

	limits["memory"] = "256Mi"
	return true
}

func addCPURequest(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	resources, ok := container.GetMap("resources")
	if !ok {
		resources = make(yaml.Map)
		container["resources"] = resources
	}

	requests, ok := resources.GetMap("requests")
	if !ok {
		requests = make(yaml.Map)
		resources["requests"] = requests
	}

	if _, exists := requests["cpu"]; exists {
		return false
	}

	requests["cpu"] = "100m"
	return true
}

func addMemoryRequest(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	resources, ok := container.GetMap("resources")
	if !ok {
		resources = make(yaml.Map)
		container["resources"] = resources
	}

	requests, ok := resources.GetMap("requests")
	if !ok {
		requests = make(yaml.Map)
		resources["requests"] = requests
	}

	if _, exists := requests["memory"]; exists {
		return false
	}

	requests["memory"] = "128Mi"
	return true
}

func fixImageTag(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	image, _ := container.GetString("image")
	if image == "" {
		return false
	}

	if strings.HasSuffix(image, ":latest") {
		container["image"] = strings.TrimSuffix(image, ":latest") + ":v1.0.0"
	} else if !strings.Contains(image, ":") {
		container["image"] = image + ":v1.0.0"
	} else {
		return false
	}
	return true
}

func addLivenessProbe(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	if _, exists := container["livenessProbe"]; exists {
		return false
	}

	container["livenessProbe"] = yaml.Map{
		"httpGet": yaml.Map{
			"path": "/health",
			"port": 8080,
		},
		"initialDelaySeconds": 30,
		"periodSeconds":       10,
		"timeoutSeconds":      5,
		"failureThreshold":    3,
	}
	return true
}

func addReadinessProbe(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	if _, exists := container["readinessProbe"]; exists {
		return false
	}

	container["readinessProbe"] = yaml.Map{
		"httpGet": yaml.Map{
			"path": "/ready",
			"port": 8080,
		},
		"initialDelaySeconds": 10,
		"periodSeconds":       5,
		"timeoutSeconds":      3,
		"failureThreshold":    3,
	}
	return true
}

func addSecurityContext(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	if _, exists := container["securityContext"]; exists {
		return false
	}

	container["securityContext"] = yaml.Map{
		"runAsNonRoot":             true,
		"runAsUser":                1000,
		"runAsGroup":               1000,
		"allowPrivilegeEscalation": false,
		"readOnlyRootFilesystem":   true,
	}
	return true
}

func fixRunAsUser(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	sc, ok := container.GetMap("securityContext")
	if !ok {
		sc = make(yaml.Map)
		container["securityContext"] = sc
	}

	sc["runAsNonRoot"] = true
	sc["runAsUser"] = 1000
	sc["runAsGroup"] = 1000
	return true
}

func fixPrivilegeEscalation(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	sc, ok := container.GetMap("securityContext")
	if !ok {
		sc = make(yaml.Map)
		container["securityContext"] = sc
	}

	sc["allowPrivilegeEscalation"] = false
	return true
}

func removePrivileged(resource yaml.Map, containerName string) bool {
	container, ok := getContainerSpec(resource, containerName)
	if !ok {
		return false
	}

	sc, ok := container.GetMap("securityContext")
	if !ok {
		return false
	}

	delete(sc, "privileged")
	return true
}

func increaseReplicas(resource yaml.Map) bool {
	spec, ok := resource.GetMap("spec")
	if !ok {
		return false
	}

	replicas, _ := spec.GetInt("replicas")
	if replicas >= 2 {
		return false
	}

	spec["replicas"] = 3
	return true
}

func setReplicas(resource yaml.Map) bool {
	spec, ok := resource.GetMap("spec")
	if !ok {
		return false
	}

	if _, exists := spec["replicas"]; exists {
		return false
	}

	spec["replicas"] = 3
	return true
}

func encodeSecretData(resource yaml.Map, path string) bool {
	data, ok := resource.GetMap("data")
	if !ok {
		return false
	}

	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return false
	}

	key := parts[1]
	if value, exists := data[key]; exists {
		if strValue, ok := value.(string); ok {
			data[key] = encodeBase64(strValue)
			return true
		}
	}
	return false
}

func encodeBase64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func fixFSGroup(resource yaml.Map) bool {
	spec, ok := resource.GetMap("spec")
	if !ok {
		return false
	}
	template, ok := spec.GetMap("template")
	if !ok {
		return false
	}
	podSpec, ok := template.GetMap("spec")
	if !ok {
		return false
	}
	sc, ok := podSpec.GetMap("securityContext")
	if !ok {
		return false
	}

	fsGroup, _ := sc.GetInt("fsGroup")
	if fsGroup == 0 {
		sc["fsGroup"] = 1000
		return true
	}
	return false
}

func generateDiff(original, modified string) string {
	origLines := strings.Split(original, "\n")
	modLines := strings.Split(modified, "\n")

	maxLen := len(origLines)
	if len(modLines) > maxLen {
		maxLen = len(modLines)
	}

	var diff strings.Builder
	diff.WriteString("--- original\n")
	diff.WriteString("+++ modified\n")

	for i := 0; i < maxLen; i++ {
		var origLine, modLine string
		if i < len(origLines) {
			origLine = origLines[i]
		}
		if i < len(modLines) {
			modLine = modLines[i]
		}

		if origLine == modLine {
			if origLine != "" {
				diff.WriteString(fmt.Sprintf("  %s\n", origLine))
			}
		} else {
			if origLine != "" {
				diff.WriteString(fmt.Sprintf("- %s\n", origLine))
			}
			if modLine != "" {
				diff.WriteString(fmt.Sprintf("+ %s\n", modLine))
			}
		}
	}

	return diff.String()
}

func FormatSuggestions(suggestions []Suggestion) string {
	var sb strings.Builder

	for i, s := range suggestions {
		sb.WriteString(fmt.Sprintf("\n=== 建议 %d: [%s] %s ===\n", i+1, s.Severity, s.CheckName))
		sb.WriteString(s.Description)
		sb.WriteString("\n\n")
		sb.WriteString("修改路径: " + s.Path)
		sb.WriteString("\n\n")
		sb.WriteString("Diff:\n")
		sb.WriteString(s.Diff)
		sb.WriteString("\n")
	}

	return sb.String()
}
