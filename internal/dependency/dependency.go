package dependency

import (
	"fmt"
	"strings"

	"test383/internal/analyzer"
	"test383/internal/yaml"
)

type DependencyNode struct {
	Name     string
	Type     string
	Children []*DependencyNode
	Parents  []*DependencyNode
}

type DependencyGraph struct {
	Nodes map[string]*DependencyNode
}

func NewDependencyGraph() *DependencyGraph {
	return &DependencyGraph{
		Nodes: make(map[string]*DependencyNode),
	}
}

func (g *DependencyGraph) AddNode(name, typ string) *DependencyNode {
	key := fmt.Sprintf("%s/%s", typ, name)
	if node, exists := g.Nodes[key]; exists {
		return node
	}
	node := &DependencyNode{
		Name: name,
		Type: typ,
	}
	g.Nodes[key] = node
	return node
}

func (g *DependencyGraph) AddEdge(parentName, parentType, childName, childType string) {
	parent := g.AddNode(parentName, parentType)
	child := g.AddNode(childName, childType)
	parent.Children = append(parent.Children, child)
	child.Parents = append(child.Parents, parent)
}

func BuildK8sDependencyGraph(resources []analyzer.Resource) *DependencyGraph {
	graph := NewDependencyGraph()

	var deployments []analyzer.Resource
	var services []analyzer.Resource
	var ingresses []analyzer.Resource
	var configMaps []analyzer.Resource
	var secrets []analyzer.Resource

	for _, r := range resources {
		graph.AddNode(r.Name, string(r.Type))
		switch r.Type {
		case analyzer.Deployment, analyzer.StatefulSet, analyzer.DaemonSet:
			deployments = append(deployments, r)
		case analyzer.Service:
			services = append(services, r)
		case analyzer.Ingress:
			ingresses = append(ingresses, r)
		case analyzer.ConfigMap:
			configMaps = append(configMaps, r)
		case analyzer.Secret:
			secrets = append(secrets, r)
		}
	}

	for _, svc := range services {
		svcSpec := svc.GetServiceSpec()
		if svcSpec == nil {
			continue
		}

		for _, dep := range deployments {
			templateLabels := dep.GetTemplateLabels()
			if selectorMatches(svcSpec.Selector, templateLabels) {
				graph.AddEdge(svc.Name, "Service", dep.Name, string(dep.Type))
			}
		}
	}

	for _, ing := range ingresses {
		ingSpec, ok := ing.Raw.GetMap("spec")
		if !ok {
			continue
		}
		rules, ok := ingSpec.GetList("rules")
		if !ok {
			continue
		}

		for _, rule := range rules {
			ruleMap, ok := rule.(yaml.Map)
			if !ok {
				continue
			}
			http, ok := ruleMap.GetMap("http")
			if !ok {
				continue
			}
			paths, ok := http.GetList("paths")
			if !ok {
				continue
			}

			for _, path := range paths {
				pathMap, ok := path.(yaml.Map)
				if !ok {
					continue
				}
				backend, ok := pathMap.GetMap("backend")
				if !ok {
					continue
				}
				service, ok := backend.GetMap("service")
				if !ok {
					continue
				}
				svcName, _ := service.GetString("name")
				if svcName != "" {
					graph.AddEdge(ing.Name, "Ingress", svcName, "Service")
				}
			}
		}
	}

	for _, dep := range deployments {
		containers := dep.GetContainers()
		for _, container := range containers {
			for _, env := range container.Env {
				if env.ValueFrom == nil {
					continue
				}
				if cm, ok := env.ValueFrom["configMapKeyRef"].(map[string]interface{}); ok {
					if cmName, ok := cm["name"].(string); ok {
						for _, cmResource := range configMaps {
							if cmResource.Name == cmName {
								graph.AddEdge(dep.Name, string(dep.Type), cmName, "ConfigMap")
							}
						}
					}
				}
				if sec, ok := env.ValueFrom["secretKeyRef"].(map[string]interface{}); ok {
					if secName, ok := sec["name"].(string); ok {
						for _, secResource := range secrets {
							if secResource.Name == secName {
								graph.AddEdge(dep.Name, string(dep.Type), secName, "Secret")
							}
						}
					}
				}
			}

			for _, vm := range container.VolumeMounts {
				spec, ok := dep.Raw.GetMap("spec")
				if !ok {
					continue
				}
				template, ok := spec.GetMap("template")
				if !ok {
					continue
				}
				podSpec, ok := template.GetMap("spec")
				if !ok {
					continue
				}
				volumes, ok := podSpec.GetList("volumes")
				if !ok {
					continue
				}

				for _, vol := range volumes {
					volMap, ok := vol.(yaml.Map)
					if !ok {
						continue
					}
					volName, _ := volMap.GetString("name")
					if volName != vm.Name {
						continue
					}

					if cm, ok := volMap.GetMap("configMap"); ok {
						cmName, _ := cm.GetString("name")
						if cmName != "" {
							for _, cmResource := range configMaps {
								if cmResource.Name == cmName {
									graph.AddEdge(dep.Name, string(dep.Type), cmName, "ConfigMap")
								}
							}
						}
					}
					if sec, ok := volMap.GetMap("secret"); ok {
						secName, _ := sec.GetString("secretName")
						if secName != "" {
							for _, secResource := range secrets {
								if secResource.Name == secName {
									graph.AddEdge(dep.Name, string(dep.Type), secName, "Secret")
								}
							}
						}
					}
				}
			}
		}
	}

	return graph
}

func selectorMatches(selector, labels map[string]string) bool {
	if len(selector) == 0 || len(labels) == 0 {
		return false
	}
	for k, v := range selector {
		if labelValue, exists := labels[k]; !exists || labelValue != v {
			return false
		}
	}
	return true
}

func (g *DependencyGraph) GenerateASCIIGraph() string {
	if len(g.Nodes) == 0 {
		return "No dependencies found."
	}

	maxNameLen := 0
	for _, node := range g.Nodes {
		displayLen := len(node.Type) + len(node.Name) + 4
		if displayLen > maxNameLen {
			maxNameLen = displayLen
		}
	}
	lineWidth := maxNameLen + 20

	visited := make(map[string]bool)
	var sb strings.Builder

	title := "Resource Dependency Graph"
	sb.WriteString(title + "\n")
	sb.WriteString(strings.Repeat("=", lineWidth) + "\n\n")

	rootNodes := g.getRootNodes()
	for i, root := range rootNodes {
		isLast := i == len(rootNodes)-1
		g.printNode(root, "", isLast, true, visited, &sb, lineWidth)
	}

	return sb.String()
}

func (g *DependencyGraph) getRootNodes() []*DependencyNode {
	var roots []*DependencyNode
	for _, node := range g.Nodes {
		if len(node.Parents) == 0 {
			roots = append(roots, node)
		}
	}
	return roots
}

func (g *DependencyGraph) printNode(node *DependencyNode, prefix string, isLast bool, isRoot bool, visited map[string]bool, sb *strings.Builder, lineWidth int) {
	key := fmt.Sprintf("%s/%s", node.Type, node.Name)
	var line strings.Builder

	if !isRoot {
		if isLast {
			line.WriteString(prefix + "└── ")
		} else {
			line.WriteString(prefix + "├── ")
		}
	}

	if visited[key] {
		line.WriteString(fmt.Sprintf("[%s] %s (already shown)", node.Type, node.Name))
	} else {
		visited[key] = true
		line.WriteString(fmt.Sprintf("[%s] %s", node.Type, node.Name))
	}

	content := line.String()
	if len(content) < lineWidth {
		content = content + strings.Repeat(" ", lineWidth-len(content))
	}
	sb.WriteString(content + "\n")

	if visited[key] && !isRoot {
		return
	}

	if len(node.Children) == 0 {
		return
	}

	var newPrefix string
	if isRoot {
		newPrefix = prefix
	} else if isLast {
		newPrefix = prefix + "    "
	} else {
		newPrefix = prefix + "│   "
	}

	for i, child := range node.Children {
		childIsLast := i == len(node.Children)-1
		g.printNode(child, newPrefix, childIsLast, false, visited, sb, lineWidth)
	}
}

func (g *DependencyGraph) GenerateDependencyReport() string {
	var sb strings.Builder

	sb.WriteString("Dependency Report\n")
	sb.WriteString(strings.Repeat("=", 60) + "\n\n")

	sb.WriteString(fmt.Sprintf("Total nodes: %d\n\n", len(g.Nodes)))

	for key, node := range g.Nodes {
		sb.WriteString(fmt.Sprintf("%s:\n", key))
		if len(node.Children) > 0 {
			sb.WriteString("  Depends on:\n")
			for _, child := range node.Children {
				sb.WriteString(fmt.Sprintf("    - [%s] %s\n", child.Type, child.Name))
			}
		}
		if len(node.Parents) > 0 {
			sb.WriteString("  Used by:\n")
			for _, parent := range node.Parents {
				sb.WriteString(fmt.Sprintf("    - [%s] %s\n", parent.Type, parent.Name))
			}
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

func BuildDockerComposeDependencyGraph(config *analyzer.DockerComposeConfig) *DependencyGraph {
	graph := NewDependencyGraph()

	for name, _ := range config.Services {
		graph.AddNode(name, "Service")
	}

	for name, service := range config.Services {
		for _, dep := range service.DependsOn {
			graph.AddEdge(name, "Service", dep, "Service")
		}
	}

	return graph
}
