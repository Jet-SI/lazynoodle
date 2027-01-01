package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Only project metadata is exported. Never resolve extends, secrets, hooks or tools.
func inspectFactory(args []string, out io.Writer) error {
	const usage = "lazynoodle factory inspect FILE"
	if wantsHelp(args) {
		_, err := io.WriteString(out, usage+"\n")
		return err
	}
	if len(args) != 2 || args[0] != "inspect" {
		return errors.New(usage)
	}
	info, err := os.Stat(args[1])
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return errors.New("expected factory YAML <= 1 MiB")
	}
	f, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	d := yaml.NewDecoder(io.LimitReader(f, 1<<20+1))
	var doc yaml.Node
	if d.Decode(&doc) != nil || d.Decode(new(yaml.Node)) != io.EOF || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || !plainFactory(doc.Content[0], 0) {
		return errors.New("expected one YAML mapping without aliases or duplicate keys")
	}
	var m map[string]any
	if doc.Decode(&m) != nil {
		return errors.New("invalid factory manifest")
	}
	name, _ := m["name"].(string)
	repos, ok := m["repositories"].([]any)
	if m["schemaVersion"] != "0.2.0" || strings.TrimSpace(name) == "" || !ok || len(repos) == 0 {
		return errors.New("expected schemaVersion 0.2.0, name and repositories")
	}
	_, worker := m["workerDefaults"]
	_, agent := m["agentDefaults"]
	_, extends := m["extends"]
	if worker && agent || !worker && !agent && !extends {
		return errors.New("expected workerDefaults, agentDefaults or extends. Do not mix defaults")
	}
	for _, k := range []string{"workerDefaults", "agentDefaults"} {
		if x, ok := m[k]; ok {
			if _, valid := x.(map[string]any); !valid {
				return errors.New("invalid defaults")
			}
		}
	}
	var names []string
	for _, r := range repos {
		o, _ := r.(map[string]any)
		owner, _ := o["owner"].(string)
		repo, _ := o["name"].(string)
		if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
			return errors.New("repository requires owner and name")
		}
		names = append(names, owner+"/"+repo)
	}
	fmt.Fprintf(out, "Read-only metadata preview · partial validation / 只读预览，仅校验部分字段\n%q · 0.2.0\n", name)
	for _, n := range names {
		fmt.Fprintf(out, "  %q\n", n)
	}
	fmt.Fprintf(out, "Other top-level fields ignored / 未导入的其他字段数 %d\n", len(m)-3)
	return nil
}

func plainFactory(n *yaml.Node, depth int) bool {
	if depth > 48 || n.Kind == yaml.AliasNode || n.Anchor != "" {
		return false
	}
	if n.Kind == yaml.MappingNode {
		keys := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" || keys[k.Value] {
				return false
			}
			keys[k.Value] = true
		}
	}
	for _, child := range n.Content {
		if !plainFactory(child, depth+1) {
			return false
		}
	}
	return true
}
