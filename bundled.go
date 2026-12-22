package nordveil

import "embed"

// DocsFS bundles project markdown documentation, changelog, and package metadata into core.
//
//go:embed README.md CHANGELOG.md docs/*.md go.mod ui/package.json ui/package-lock.json
var DocsFS embed.FS
