package stoserver

import (
	"io"
	"strings"
	"testing"
)

func TestServerRequiresExplicitBlobMode(t *testing.T) {
	for _, tt := range []struct {
		name     string
		mode     string
		ok       bool
		readOnly bool
	}{
		{name: "missing"},
		{name: "invalid", mode: "auto"},
		{name: "read-only", mode: "read-only", ok: true, readOnly: true},
		{name: "read-write", mode: "read-write", ok: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			readOnly, err := parseBlobMode(tt.mode)
			if tt.ok {
				if err != nil || readOnly != tt.readOnly {
					t.Fatalf("want readOnly=%t, got %t and error %v", tt.readOnly, readOnly, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "--blob-mode=read-only or --blob-mode=read-write") {
				t.Fatalf("want an error listing the allowed blob modes, got %v", err)
			}
		})
	}
}

func TestServerSubcommandDoesNotRequireBlobMode(t *testing.T) {
	cmd := Entrypoint()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"dbimport"})
	if err := cmd.Execute(); err == nil || err.Error() != "temporarily not implemented" {
		t.Fatalf("want the dbimport command's error, got %v", err)
	}
}
