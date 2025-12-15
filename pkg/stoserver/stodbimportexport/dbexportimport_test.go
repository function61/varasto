package stodbimportexport

import (
	"testing"

	"github.com/function61/gokit/testing/assert"
)

func TestBackupHeaderWritingAndParsing(t *testing.T) {
	backupHeader := makeBackupHeader(backupHeaderJSON{NodeID: "RH7j", SchemaVersion: 314})

	assert.Equal(t, backupHeader, `# Varasto-DB-snapshot{"node_id":"RH7j","schema_version":314}`)

	details, err := parseBackupHeader(backupHeader)
	assert.Ok(t, err)

	assert.Equal(t, details.NodeID, "RH7j")
	assert.Equal(t, details.SchemaVersion, 314)
}
