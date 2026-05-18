package checks

import (
	"encoding/base64"
	"fmt"
	"strings"

	"test383/internal/analyzer"
)

type Severity string

const (
	SeverityCritical Severity = "CRITICAL"
	SeverityHigh     Severity = "HIGH"
	SeverityMedium   Severity = "MEDIUM"
	SeverityLow      Severity = "LOW"
	SeverityInfo     Severity = "INFO"
)

type CheckResult struct {
	ResourceName string
	ResourceType string
	Container    string
	CheckName    string
	Severity     Severity
	Message      string
	Suggestion   string
	Path         string
}

type AllResults struct {
	K8sResults  []CheckResult
	ComposeResults []CheckResult
}

func CheckAllResources(resources []analyzer.Resource) []CheckResult {
	var results []CheckResult
	for _, resource := range resources {
		results = append(results, CheckResource(resource)...)
	}
	results = append(results, CheckDuplicateResources(resources)...)
	return results
}

func CheckResource(resource analyzer.Resource) []CheckResult {
	var results []CheckResult

	switch resource.Type {
	case analyzer.Deployment, analyzer.StatefulSet, analyzer.DaemonSet:
		results = append(results, CheckReplicas(resource)...)
		results = append(results, CheckContainers(resource)...)
		results = append(results, CheckPodSecurityContext(resource)...)
	case analyzer.Pod:
		results = append(results, CheckContainers(resource)...)
		results = append(results, CheckPodSecurityContext(resource)...)
	case analyzer.Job, analyzer.CronJob:
		results = append(results, CheckContainers(resource)...)
	case analyzer.Secret:
		results = append(results, CheckSecretData(resource)...)
	case analyzer.Service:
		results = append(results, CheckService(resource)...)
	}

	return results
}

func CheckContainers(resource analyzer.Resource) []CheckResult {
	var results []CheckResult
	containers := resource.GetContainers()

	for _, container := range containers {
		results = append(results, CheckResourceLimits(resource, container)...)
		results = append(results, CheckImageTag(resource, container)...)
		results = append(results, CheckHealthChecks(resource, container)...)
		results = append(results, CheckContainerSecurityContext(resource, container)...)
	}

	return results
}

func CheckResourceLimits(resource analyzer.Resource, container analyzer.Container) []CheckResult {
	var results []CheckResult

	if container.Resources == nil {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "资源限制未设置",
			Severity:     SeverityHigh,
			Message:      "容器未设置CPU和内存资源限制",
			Suggestion:   "建议为容器设置resources.limits和resources.requests",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].resources", container.Name),
		})
		return results
	}

	hasCPULimit := false
	hasMemoryLimit := false
	hasCPURequest := false
	hasMemoryRequest := false

	if container.Resources.Limits != nil {
		_, hasCPULimit = container.Resources.Limits["cpu"]
		_, hasMemoryLimit = container.Resources.Limits["memory"]
	}
	if container.Resources.Requests != nil {
		_, hasCPURequest = container.Resources.Requests["cpu"]
		_, hasMemoryRequest = container.Resources.Requests["memory"]
	}

	if !hasCPULimit {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "CPU限制未设置",
			Severity:     SeverityHigh,
			Message:      "容器未设置CPU资源限制",
			Suggestion:   "建议添加resources.limits.cpu，例如: \"500m\"",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].resources.limits.cpu", container.Name),
		})
	}

	if !hasMemoryLimit {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "内存限制未设置",
			Severity:     SeverityHigh,
			Message:      "容器未设置内存资源限制",
			Suggestion:   "建议添加resources.limits.memory，例如: \"256Mi\"",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].resources.limits.memory", container.Name),
		})
	}

	if !hasCPURequest {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "CPU请求未设置",
			Severity:     SeverityMedium,
			Message:      "容器未设置CPU资源请求",
			Suggestion:   "建议添加resources.requests.cpu，例如: \"100m\"",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].resources.requests.cpu", container.Name),
		})
	}

	if !hasMemoryRequest {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "内存请求未设置",
			Severity:     SeverityMedium,
			Message:      "容器未设置内存资源请求",
			Suggestion:   "建议添加resources.requests.memory，例如: \"128Mi\"",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].resources.requests.memory", container.Name),
		})
	}

	return results
}

func CheckImageTag(resource analyzer.Resource, container analyzer.Container) []CheckResult {
	var results []CheckResult

	if container.Image == "" {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "镜像未指定",
			Severity:     SeverityCritical,
			Message:      "容器未指定镜像",
			Suggestion:   "请指定有效的容器镜像",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].image", container.Name),
		})
		return results
	}

	if container.ImageTag == "latest" || container.ImageTag == "" {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "镜像标签不明确",
			Severity:     SeverityHigh,
			Message:      fmt.Sprintf("容器使用了latest标签或无标签: %s", container.Image),
			Suggestion:   "建议使用具体的版本标签，例如: v1.0.0",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].image", container.Name),
		})
	}

	return results
}

func CheckHealthChecks(resource analyzer.Resource, container analyzer.Container) []CheckResult {
	var results []CheckResult

	if container.LivenessProbe == nil {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "缺少liveness probe",
			Severity:     SeverityMedium,
			Message:      "容器未配置liveness probe",
			Suggestion:   "建议添加livenessProbe用于检测容器存活状态",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].livenessProbe", container.Name),
		})
	}

	if container.ReadinessProbe == nil {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "缺少readiness probe",
			Severity:     SeverityMedium,
			Message:      "容器未配置readiness probe",
			Suggestion:   "建议添加readinessProbe用于检测容器就绪状态",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].readinessProbe", container.Name),
		})
	}

	return results
}

func CheckContainerSecurityContext(resource analyzer.Resource, container analyzer.Container) []CheckResult {
	var results []CheckResult

	if container.SecurityContext == nil {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "缺少安全上下文",
			Severity:     SeverityHigh,
			Message:      "容器未配置securityContext，可能以root用户运行",
			Suggestion:   "建议添加securityContext，设置runAsNonRoot: true和runAsUser",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].securityContext", container.Name),
		})
		return results
	}

	runAsNonRoot, _ := container.SecurityContext["runAsNonRoot"].(bool)
	runAsUser, hasRunAsUser := container.SecurityContext["runAsUser"]

	if !runAsNonRoot && !hasRunAsUser {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "可能以root运行",
			Severity:     SeverityHigh,
			Message:      "容器未设置runAsNonRoot或runAsUser，可能以root用户运行",
			Suggestion:   "建议设置runAsNonRoot: true或指定runAsUser为非0用户",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].securityContext", container.Name),
		})
	} else if hasRunAsUser {
		if uid, ok := runAsUser.(int); ok && uid == 0 {
			results = append(results, CheckResult{
				ResourceName: resource.Name,
				ResourceType: string(resource.Type),
				Container:    container.Name,
				CheckName:    "以root用户运行",
				Severity:     SeverityCritical,
				Message:      "容器配置为以root用户(UID 0)运行",
				Suggestion:   "建议将runAsUser设置为非0用户，例如: 1000",
				Path:         fmt.Sprintf("spec.template.spec.containers[%s].securityContext.runAsUser", container.Name),
			})
		}
	}

	allowPrivilegeEscalation, hasAllowPrivilegeEscalation := container.SecurityContext["allowPrivilegeEscalation"].(bool)
	if !hasAllowPrivilegeEscalation || allowPrivilegeEscalation {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "允许特权升级",
			Severity:     SeverityHigh,
			Message:      "容器未禁用allowPrivilegeEscalation",
			Suggestion:   "建议设置allowPrivilegeEscalation: false",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].securityContext.allowPrivilegeEscalation", container.Name),
		})
	}

	privileged, hasPrivileged := container.SecurityContext["privileged"].(bool)
	if hasPrivileged && privileged {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			Container:    container.Name,
			CheckName:    "特权模式",
			Severity:     SeverityCritical,
			Message:      "容器运行在特权模式",
			Suggestion:   "建议移除privileged: true配置",
			Path:         fmt.Sprintf("spec.template.spec.containers[%s].securityContext.privileged", container.Name),
		})
	}

	return results
}

func CheckPodSecurityContext(resource analyzer.Resource) []CheckResult {
	var results []CheckResult
	sc := resource.GetPodSecurityContext()

	if sc == nil {
		return results
	}

	runAsNonRoot, _ := sc["runAsNonRoot"].(bool)
	_, hasRunAsUser := sc["runAsUser"]

	if !runAsNonRoot && !hasRunAsUser {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			CheckName:    "Pod级安全上下文缺失",
			Severity:     SeverityMedium,
			Message:      "Pod级securityContext未设置用户限制",
			Suggestion:   "建议在Pod级securityContext中设置runAsNonRoot: true",
			Path:         "spec.template.spec.securityContext",
		})
	}

	if fsGroup, hasFSGroup := sc["fsGroup"]; hasFSGroup {
		if gid, ok := fsGroup.(int); ok && gid == 0 {
			results = append(results, CheckResult{
				ResourceName: resource.Name,
				ResourceType: string(resource.Type),
				CheckName:    "fsGroup使用root组",
				Severity:     SeverityHigh,
				Message:      "fsGroup设置为0(root组)",
				Suggestion:   "建议将fsGroup设置为非0组",
				Path:         "spec.template.spec.securityContext.fsGroup",
			})
		}
	}

	return results
}

func CheckSecretData(resource analyzer.Resource) []CheckResult {
	var results []CheckResult

	if resource.Data == nil {
		return results
	}

	for key, value := range resource.Data {
		if strValue, ok := value.(string); ok {
			decoded, err := base64.StdEncoding.DecodeString(strValue)
			if err != nil {
				results = append(results, CheckResult{
					ResourceName: resource.Name,
					ResourceType: string(resource.Type),
					CheckName:    "Secret数据未Base64编码",
					Severity:     SeverityCritical,
					Message:      fmt.Sprintf("Secret的data字段'%s'值未进行Base64编码", key),
					Suggestion:   "请使用Base64对敏感数据进行编码，例如: echo -n 'value' | base64",
					Path:         fmt.Sprintf("data.%s", key),
				})
			} else if isAllPrintableASCII(decoded) {
				results = append(results, CheckResult{
					ResourceName: resource.Name,
					ResourceType: string(resource.Type),
					CheckName:    "Secret疑似明文",
					Severity:     SeverityHigh,
					Message:      fmt.Sprintf("Secret的data字段'%s'疑似明文，请确认是否已base64编码", key),
					Suggestion:   "请使用Base64对敏感数据进行编码，例如: echo -n 'value' | base64",
					Path:         fmt.Sprintf("data.%s", key),
				})
			}
		}
	}

	return results
}

func isAllPrintableASCII(data []byte) bool {
	for _, b := range data {
		if b < 0x20 || b > 0x7E {
			return false
		}
	}
	return true
}

func CheckReplicas(resource analyzer.Resource) []CheckResult {
	var results []CheckResult

	if resource.Type != analyzer.Deployment && resource.Type != analyzer.StatefulSet {
		return results
	}

	replicas, ok := resource.GetReplicas()
	if !ok {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			CheckName:    "副本数未设置",
			Severity:     SeverityLow,
			Message:      "未设置replicas，默认值为1",
			Suggestion:   "建议显式设置replicas数量，生产环境建议至少2个副本",
			Path:         "spec.replicas",
		})
		return results
	}

	if replicas == 1 {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			CheckName:    "单副本部署",
			Severity:     SeverityMedium,
			Message:      "Deployment仅配置了1个副本，存在单点故障风险",
			Suggestion:   "建议在生产环境配置至少2个副本以实现高可用",
			Path:         "spec.replicas",
		})
	}

	return results
}

func CheckService(resource analyzer.Resource) []CheckResult {
	var results []CheckResult
	svcSpec := resource.GetServiceSpec()
	if svcSpec == nil {
		return results
	}

	if len(svcSpec.Selector) == 0 {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			CheckName:    "Service无选择器",
			Severity:     SeverityInfo,
			Message:      "Service未配置selector，可能用于外部服务代理",
			Suggestion:   "如果需要代理Cluster内部Pod，请确认selector配置正确",
			Path:         "spec.selector",
		})
	}

	if svcSpec.Type == "LoadBalancer" {
		results = append(results, CheckResult{
			ResourceName: resource.Name,
			ResourceType: string(resource.Type),
			CheckName:    "LoadBalancer类型Service",
			Severity:     SeverityInfo,
			Message:      "使用LoadBalancer类型Service会产生额外的云服务费用",
			Suggestion:   "如非必要，可考虑使用ClusterIP + Ingress的方式暴露服务",
			Path:         "spec.type",
		})
	}

	return results
}

func CheckDuplicateResources(resources []analyzer.Resource) []CheckResult {
	var results []CheckResult
	resourceMap := make(map[string][]analyzer.Resource)

	for _, r := range resources {
		key := fmt.Sprintf("%s/%s", r.Type, r.Name)
		resourceMap[key] = append(resourceMap[key], r)
	}

	for key, rs := range resourceMap {
		if len(rs) > 1 {
			files := make([]string, 0, len(rs))
			for _, r := range rs {
				files = append(files, r.FileName)
			}
			results = append(results, CheckResult{
				ResourceName: rs[0].Name,
				ResourceType: string(rs[0].Type),
				CheckName:    "重复资源定义",
				Severity:     SeverityHigh,
				Message:      fmt.Sprintf("资源 %s 在多个文件中定义: %s", key, strings.Join(files, ", ")),
				Suggestion:   "建议移除重复的资源定义，保留一个权威版本",
				Path:         key,
			})
		}
	}

	return results
}

func CheckDockerCompose(config *analyzer.DockerComposeConfig) []CheckResult {
	var results []CheckResult

	for name, service := range config.Services {
		results = append(results, CheckComposeService(name, service)...)
	}

	return results
}

func CheckComposeService(name string, service analyzer.DockerComposeService) []CheckResult {
	var results []CheckResult

	if service.Image == "" && service.Build == nil {
		results = append(results, CheckResult{
			ResourceName: name,
			ResourceType: "DockerCompose",
			CheckName:    "镜像或构建上下文未指定",
			Severity:     SeverityCritical,
			Message:      "服务未指定image或build",
			Suggestion:   "请指定image或build配置",
			Path:         fmt.Sprintf("services.%s", name),
		})
		return results
	}

	if service.Image != "" {
		if service.ImageTag == "latest" || service.ImageTag == "" {
			results = append(results, CheckResult{
				ResourceName: name,
				ResourceType: "DockerCompose",
				CheckName:    "镜像标签不明确",
				Severity:     SeverityHigh,
				Message:      fmt.Sprintf("服务使用了latest标签或无标签: %s", service.Image),
				Suggestion:   "建议使用具体的版本标签，例如: v1.0.0",
				Path:         fmt.Sprintf("services.%s.image", name),
			})
		}
	}

	if service.HealthCheck == nil {
		results = append(results, CheckResult{
			ResourceName: name,
			ResourceType: "DockerCompose",
			CheckName:    "缺少健康检查",
			Severity:     SeverityMedium,
			Message:      "服务未配置healthcheck",
			Suggestion:   "建议添加healthcheck配置",
			Path:         fmt.Sprintf("services.%s.healthcheck", name),
		})
	}

	if service.User == "" {
		results = append(results, CheckResult{
			ResourceName: name,
			ResourceType: "DockerCompose",
			CheckName:    "未指定运行用户",
			Severity:     SeverityHigh,
			Message:      "服务未指定user，可能以root用户运行",
			Suggestion:   "建议指定非root用户运行，例如: user: \"1000:1000\"",
			Path:         fmt.Sprintf("services.%s.user", name),
		})
	}

	if service.Deploy != nil {
		if resources, ok := service.Deploy["resources"].(map[string]interface{}); ok {
			if limits, ok := resources["limits"].(map[string]interface{}); ok {
				_, hasCPULimit := limits["cpus"]
				_, hasMemoryLimit := limits["memory"]
				if !hasCPULimit {
					results = append(results, CheckResult{
						ResourceName: name,
						ResourceType: "DockerCompose",
						CheckName:    "CPU限制未设置",
						Severity:     SeverityHigh,
						Message:      "服务未设置CPU限制",
						Suggestion:   "建议设置deploy.resources.limits.cpus",
						Path:         fmt.Sprintf("services.%s.deploy.resources.limits.cpus", name),
					})
				}
				if !hasMemoryLimit {
					results = append(results, CheckResult{
						ResourceName: name,
						ResourceType: "DockerCompose",
						CheckName:    "内存限制未设置",
						Severity:     SeverityHigh,
						Message:      "服务未设置内存限制",
						Suggestion:   "建议设置deploy.resources.limits.memory",
						Path:         fmt.Sprintf("services.%s.deploy.resources.limits.memory", name),
					})
				}
			}
		}
	}

	return results
}
