package analyzer

import (
	"strings"

	"test383/internal/yaml"
)

type ResourceType string

const (
	Deployment  ResourceType = "Deployment"
	Service     ResourceType = "Service"
	ConfigMap   ResourceType = "ConfigMap"
	Secret      ResourceType = "Secret"
	Ingress     ResourceType = "Ingress"
	DaemonSet   ResourceType = "DaemonSet"
	StatefulSet ResourceType = "StatefulSet"
	Pod         ResourceType = "Pod"
	Job         ResourceType = "Job"
	CronJob     ResourceType = "CronJob"
	Unknown     ResourceType = "Unknown"
)

type Resource struct {
	Type     ResourceType
	Kind     string
	Name     string
	Metadata map[string]interface{}
	Spec     map[string]interface{}
	Data     map[string]interface{}
	Raw      yaml.Map
	FileName string
}

type Container struct {
	Name            string
	Image           string
	ImageTag        string
	Resources       *ResourceRequirements
	LivenessProbe   map[string]interface{}
	ReadinessProbe  map[string]interface{}
	StartupProbe    map[string]interface{}
	SecurityContext map[string]interface{}
	Ports           []ContainerPort
	Env             []EnvVar
	VolumeMounts    []VolumeMount
	Raw             yaml.Map
}

type ResourceRequirements struct {
	Limits   ResourceList
	Requests ResourceList
}

type ResourceList map[string]string

type ContainerPort struct {
	Name          string
	ContainerPort int
	Protocol      string
}

type EnvVar struct {
	Name      string
	Value     string
	ValueFrom map[string]interface{}
}

type VolumeMount struct {
	Name      string
	MountPath string
	ReadOnly  bool
}

type ServiceSpec struct {
	Type     string
	Selector map[string]string
	Ports    []ServicePort
}

type ServicePort struct {
	Name       string
	Port       int
	TargetPort interface{}
	Protocol   string
	NodePort   int
}

func ParseKubernetesResources(data []byte, filename string) ([]Resource, error) {
	docs, err := yaml.UnmarshalMulti(data)
	if err != nil {
		return nil, err
	}
	var resources []Resource
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		m, ok := doc.(yaml.Map)
		if !ok {
			continue
		}
		resource, err := ParseResource(m, filename)
		if err != nil {
			return nil, err
		}
		resources = append(resources, resource)
	}
	return resources, nil
}

func ParseResource(m yaml.Map, filename string) (Resource, error) {
	kind, _ := m.GetString("kind")
	apiVersion, _ := m.GetString("apiVersion")
	metadata, _ := m.GetMap("metadata")
	spec, _ := m.GetMap("spec")
	data, _ := m.GetMap("data")

	name := ""
	if metadata != nil {
		name, _ = metadata.GetString("name")
	}

	resource := Resource{
		Kind:     kind,
		Name:     name,
		Type:     GetResourceType(kind),
		Raw:      m,
		FileName: filename,
	}

	if metadata != nil {
		resource.Metadata = yamlMapToInterface(metadata)
	}
	if spec != nil {
		resource.Spec = yamlMapToInterface(spec)
	}
	if data != nil {
		resource.Data = yamlMapToInterface(data)
	}

	_ = apiVersion
	return resource, nil
}

func GetResourceType(kind string) ResourceType {
	switch kind {
	case "Deployment":
		return Deployment
	case "Service":
		return Service
	case "ConfigMap":
		return ConfigMap
	case "Secret":
		return Secret
	case "Ingress":
		return Ingress
	case "DaemonSet":
		return DaemonSet
	case "StatefulSet":
		return StatefulSet
	case "Pod":
		return Pod
	case "Job":
		return Job
	case "CronJob":
		return CronJob
	default:
		return Unknown
	}
}

func (r *Resource) GetContainers() []Container {
	var containers []Container
	var templateSpec yaml.Map

	switch r.Type {
	case Deployment, DaemonSet, StatefulSet:
		spec, ok := r.Raw.GetMap("spec")
		if !ok {
			return containers
		}
		template, ok := spec.GetMap("template")
		if !ok {
			return containers
		}
		templateSpec, _ = template.GetMap("spec")
	case Pod:
		templateSpec, _ = r.Raw.GetMap("spec")
	case Job:
		spec, ok := r.Raw.GetMap("spec")
		if !ok {
			return containers
		}
		template, ok := spec.GetMap("template")
		if !ok {
			return containers
		}
		templateSpec, _ = template.GetMap("spec")
	case CronJob:
		spec, ok := r.Raw.GetMap("spec")
		if !ok {
			return containers
		}
		jobTemplate, ok := spec.GetMap("jobTemplate")
		if !ok {
			return containers
		}
		jobSpec, ok := jobTemplate.GetMap("spec")
		if !ok {
			return containers
		}
		template, ok := jobSpec.GetMap("template")
		if !ok {
			return containers
		}
		templateSpec, _ = template.GetMap("spec")
	default:
		return containers
	}

	if templateSpec == nil {
		return containers
	}

	containerList, ok := templateSpec.GetList("containers")
	if !ok {
		return containers
	}

	for _, item := range containerList {
		containerMap, ok := item.(yaml.Map)
		if !ok {
			continue
		}
		container := parseContainer(containerMap)
		containers = append(containers, container)
	}

	initContainers, ok := templateSpec.GetList("initContainers")
	if ok {
		for _, item := range initContainers {
			containerMap, ok := item.(yaml.Map)
			if !ok {
				continue
			}
			container := parseContainer(containerMap)
			containers = append(containers, container)
		}
	}

	return containers
}

func parseContainer(m yaml.Map) Container {
	container := Container{
		Raw: m,
	}

	container.Name, _ = m.GetString("name")
	container.Image, _ = m.GetString("image")
	container.ImageTag = extractImageTag(container.Image)

	if resources, ok := m.GetMap("resources"); ok {
		container.Resources = &ResourceRequirements{
			Limits:   make(ResourceList),
			Requests: make(ResourceList),
		}
		if limits, ok := resources.GetMap("limits"); ok {
			for k, v := range limits {
				if s, ok := v.(string); ok {
					container.Resources.Limits[k] = s
				}
			}
		}
		if requests, ok := resources.GetMap("requests"); ok {
			for k, v := range requests {
				if s, ok := v.(string); ok {
					container.Resources.Requests[k] = s
				}
			}
		}
	}

	if liveness, ok := m.GetMap("livenessProbe"); ok {
		container.LivenessProbe = yamlMapToInterface(liveness)
	}
	if readiness, ok := m.GetMap("readinessProbe"); ok {
		container.ReadinessProbe = yamlMapToInterface(readiness)
	}
	if startup, ok := m.GetMap("startupProbe"); ok {
		container.StartupProbe = yamlMapToInterface(startup)
	}
	if securityContext, ok := m.GetMap("securityContext"); ok {
		container.SecurityContext = yamlMapToInterface(securityContext)
	}

	if ports, ok := m.GetList("ports"); ok {
		for _, p := range ports {
			if pm, ok := p.(yaml.Map); ok {
				port := ContainerPort{}
				port.Name, _ = pm.GetString("name")
				port.ContainerPort, _ = pm.GetInt("containerPort")
				port.Protocol, _ = pm.GetString("protocol")
				if port.Protocol == "" {
					port.Protocol = "TCP"
				}
				container.Ports = append(container.Ports, port)
			}
		}
	}

	if envs, ok := m.GetList("env"); ok {
		for _, e := range envs {
			if em, ok := e.(yaml.Map); ok {
				env := EnvVar{}
				env.Name, _ = em.GetString("name")
				env.Value, _ = em.GetString("value")
				if vf, ok := em.GetMap("valueFrom"); ok {
					env.ValueFrom = yamlMapToInterface(vf)
				}
				container.Env = append(container.Env, env)
			}
		}
	}

	if volumeMounts, ok := m.GetList("volumeMounts"); ok {
		for _, vm := range volumeMounts {
			if vmm, ok := vm.(yaml.Map); ok {
				mount := VolumeMount{}
				mount.Name, _ = vmm.GetString("name")
				mount.MountPath, _ = vmm.GetString("mountPath")
				mount.ReadOnly, _ = vmm.GetBool("readOnly")
				container.VolumeMounts = append(container.VolumeMounts, mount)
			}
		}
	}

	return container
}

func extractImageTag(image string) string {
	if image == "" {
		return ""
	}
	parts := stringsSplitLast(image, ":")
	if len(parts) == 2 {
		if !strings.Contains(parts[1], "/") {
			return parts[1]
		}
	}
	return "latest"
}

func stringsSplitLast(s, sep string) []string {
	idx := -1
	for i := len(s) - 1; i >= 0; i-- {
		if len(sep) == 1 && s[i] == sep[0] {
			idx = i
			break
		}
	}
	if idx == -1 {
		return []string{s}
	}
	return []string{s[:idx], s[idx+len(sep):]}
}

func (r *Resource) GetReplicas() (int, bool) {
	spec, ok := r.Raw.GetMap("spec")
	if !ok {
		return 0, false
	}
	return spec.GetInt("replicas")
}

func (r *Resource) GetSelector() map[string]string {
	selector := make(map[string]string)
	var spec yaml.Map
	switch r.Type {
	case Deployment, DaemonSet, StatefulSet, Service:
		spec, _ = r.Raw.GetMap("spec")
	default:
		return selector
	}
	if spec == nil {
		return selector
	}

	var sel yaml.Map
	switch r.Type {
	case Service:
		sel, _ = spec.GetMap("selector")
	default:
		sel, _ = spec.GetMap("selector")
		if sel != nil {
			if matchLabels, ok := sel.GetMap("matchLabels"); ok {
				sel = matchLabels
			}
		}
	}

	if sel != nil {
		for k, v := range sel {
			if s, ok := v.(string); ok {
				selector[k] = s
			}
		}
	}
	return selector
}

func (r *Resource) GetTemplateLabels() map[string]string {
	labels := make(map[string]string)
	spec, ok := r.Raw.GetMap("spec")
	if !ok {
		return labels
	}
	template, ok := spec.GetMap("template")
	if !ok {
		return labels
	}
	metadata, ok := template.GetMap("metadata")
	if !ok {
		return labels
	}
	labelMap, ok := metadata.GetMap("labels")
	if !ok {
		return labels
	}
	for k, v := range labelMap {
		if s, ok := v.(string); ok {
			labels[k] = s
		}
	}
	return labels
}

func (r *Resource) GetServiceSpec() *ServiceSpec {
	if r.Type != Service {
		return nil
	}
	spec, ok := r.Raw.GetMap("spec")
	if !ok {
		return nil
	}
	svcSpec := &ServiceSpec{
		Selector: make(map[string]string),
	}
	svcSpec.Type, _ = spec.GetString("type")
	if svcSpec.Type == "" {
		svcSpec.Type = "ClusterIP"
	}

	if selector, ok := spec.GetMap("selector"); ok {
		for k, v := range selector {
			if s, ok := v.(string); ok {
				svcSpec.Selector[k] = s
			}
		}
	}

	if ports, ok := spec.GetList("ports"); ok {
		for _, p := range ports {
			if pm, ok := p.(yaml.Map); ok {
				port := ServicePort{}
				port.Name, _ = pm.GetString("name")
				port.Port, _ = pm.GetInt("port")
				port.TargetPort, _ = pm.Get("targetPort")
				port.Protocol, _ = pm.GetString("protocol")
				port.NodePort, _ = pm.GetInt("nodePort")
				if port.Protocol == "" {
					port.Protocol = "TCP"
				}
				svcSpec.Ports = append(svcSpec.Ports, port)
			}
		}
	}

	return svcSpec
}

func (r *Resource) GetPodSecurityContext() map[string]interface{} {
	spec, ok := r.Raw.GetMap("spec")
	if !ok {
		return nil
	}
	var templateSpec yaml.Map
	switch r.Type {
	case Deployment, DaemonSet, StatefulSet:
		template, ok := spec.GetMap("template")
		if !ok {
			return nil
		}
		templateSpec, _ = template.GetMap("spec")
	case Pod:
		templateSpec = spec
	}
	if templateSpec == nil {
		return nil
	}
	sc, ok := templateSpec.GetMap("securityContext")
	if !ok {
		return nil
	}
	return yamlMapToInterface(sc)
}

func yamlMapToInterface(m yaml.Map) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		result[k] = yamlNodeToInterface(v)
	}
	return result
}

func yamlNodeToInterface(n yaml.Node) interface{} {
	switch v := n.(type) {
	case yaml.Map:
		return yamlMapToInterface(v)
	case yaml.List:
		var result []interface{}
		for _, item := range v {
			result = append(result, yamlNodeToInterface(item))
		}
		return result
	default:
		return v
	}
}

type DockerComposeService struct {
	Name            string
	Image           string
	ImageTag        string
	Build           interface{}
	Ports           []string
	Environment     map[string]string
	Volumes         []string
	DependsOn       []string
	Networks        []string
	HealthCheck     map[string]interface{}
	Deploy          map[string]interface{}
	SecurityOpt     []string
	User            string
	Raw             yaml.Map
}

type DockerComposeConfig struct {
	Version  string
	Services map[string]DockerComposeService
	Networks map[string]interface{}
	Volumes  map[string]interface{}
	Secrets  map[string]interface{}
}

func ParseDockerCompose(data []byte, filename string) (*DockerComposeConfig, error) {
	node, err := yaml.Unmarshal(data)
	if err != nil {
		return nil, err
	}
	m, ok := node.(yaml.Map)
	if !ok {
		return &DockerComposeConfig{}, nil
	}

	config := &DockerComposeConfig{
		Services: make(map[string]DockerComposeService),
		Networks: make(map[string]interface{}),
		Volumes:  make(map[string]interface{}),
		Secrets:  make(map[string]interface{}),
	}

	config.Version, _ = m.GetString("version")

	if services, ok := m.GetMap("services"); ok {
		for name, svcNode := range services {
			svcMap, ok := svcNode.(yaml.Map)
			if !ok {
				continue
			}
			service := parseDockerComposeService(svcMap)
			service.Name = name
			config.Services[name] = service
		}
	}

	if networks, ok := m.GetMap("networks"); ok {
		config.Networks = yamlMapToInterface(networks)
	}

	if volumes, ok := m.GetMap("volumes"); ok {
		config.Volumes = yamlMapToInterface(volumes)
	}

	if secrets, ok := m.GetMap("secrets"); ok {
		config.Secrets = yamlMapToInterface(secrets)
	}

	return config, nil
}

func parseDockerComposeService(m yaml.Map) DockerComposeService {
	svc := DockerComposeService{
		Raw:         m,
		Environment: make(map[string]string),
	}

	svc.Image, _ = m.GetString("image")
	svc.ImageTag = extractImageTag(svc.Image)
	svc.User, _ = m.GetString("user")

	if build, ok := m.Get("build"); ok {
		svc.Build = yamlNodeToInterface(build)
	}

	if ports, ok := m.GetList("ports"); ok {
		for _, p := range ports {
			if s, ok := p.(string); ok {
				svc.Ports = append(svc.Ports, s)
			}
		}
	}

	if env, ok := m.GetMap("environment"); ok {
		for k, v := range env {
			if s, ok := v.(string); ok {
				svc.Environment[k] = s
			}
		}
	}

	if volumes, ok := m.GetList("volumes"); ok {
		for _, v := range volumes {
			if s, ok := v.(string); ok {
				svc.Volumes = append(svc.Volumes, s)
			}
		}
	}

	if dependsOn, ok := m.GetList("depends_on"); ok {
		for _, d := range dependsOn {
			if s, ok := d.(string); ok {
				svc.DependsOn = append(svc.DependsOn, s)
			}
		}
	}

	if networks, ok := m.GetList("networks"); ok {
		for _, n := range networks {
			if s, ok := n.(string); ok {
				svc.Networks = append(svc.Networks, s)
			}
		}
	}

	if healthCheck, ok := m.GetMap("healthcheck"); ok {
		svc.HealthCheck = yamlMapToInterface(healthCheck)
	}

	if deploy, ok := m.GetMap("deploy"); ok {
		svc.Deploy = yamlMapToInterface(deploy)
	}

	if securityOpt, ok := m.GetList("security_opt"); ok {
		for _, opt := range securityOpt {
			if s, ok := opt.(string); ok {
				svc.SecurityOpt = append(svc.SecurityOpt, s)
			}
		}
	}

	return svc
}
