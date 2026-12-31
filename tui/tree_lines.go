package tui

type treeEntry struct {
	Key, Parent, Label string
}

func treePrefixes(nodes []treeEntry) []string {
	lastChild := make(map[string]int)
	for i, node := range nodes {
		lastChild[node.Parent] = i
	}

	prefixes := make([]string, len(nodes))
	childIndent := make(map[string]string)
	for i, node := range nodes {
		indent, found := childIndent[node.Parent]
		switch {
		case node.Parent == "" || !found:
			childIndent[node.Key] = ""
		case lastChild[node.Parent] == i:
			prefixes[i] = indent + "└─ "
			childIndent[node.Key] = indent + "   "
		default:
			prefixes[i] = indent + "├─ "
			childIndent[node.Key] = indent + "│  "
		}
	}
	return prefixes
}
