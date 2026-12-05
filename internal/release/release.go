// Package release is what core publishes and the agent serves.
package release

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/Jaquatech/nordveil/internal/schema"
)

// API is one released API.
type API struct {
	Slug          string         `json:"slug"`
	SchemaVersion int            `json:"schemaVersion"`
	Fields        []schema.Field `json:"fields"`
	TokenHashes   []string       `json:"tokenHashes"`
}

// HashToken is how client tokens are stored and compared. Tokens are long random values.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
