// Package noodle provides the version of the LazyNoodle client.
package noodle

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var version string

func Version() string      { return strings.TrimSpace(version) }
func ShortVersion() string { return Version() }
