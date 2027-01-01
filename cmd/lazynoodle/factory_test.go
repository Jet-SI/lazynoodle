package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFactoryPreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "factory.yaml")
	body := "schemaVersion: '0.2.0'\nname: demo\nrepositories: [{owner: team, name: project}]\nworkerDefaults: {model: sample}\nsecrets: [PRIVATE_KEY]\n"
	for i, src := range []string{body, body + "name: again\n", body + "---\nname: next", strings.Replace(body, "0.2", "0.1", 1), body + "agentDefaults: {}\n", body + "extra: &a [*a]\n"} {
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		err := inspectFactory([]string{"inspect", path}, &out)
		if (err == nil) != (i == 0) || strings.Contains(out.String(), "PRIVATE_KEY") || i == 0 && !strings.Contains(out.String(), "team/project") {
			t.Fatal(i, err, out.String())
		}
	}
}
