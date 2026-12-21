package jormungandr

import (
	"testing"

	"github.com/ouroboric-dev/gungnir/schema"
)

// TestGungnirPinHasChecksFirst fails to compile while the Gungnir pin predates the loop node's ChecksFirst field.
func TestGungnirPinHasChecksFirst(t *testing.T) {
	n := schema.Node{Kind: schema.KindLoop, ChecksFirst: true}
	if !n.ChecksFirst {
		t.Fatal("ChecksFirst did not read back as true")
	}
}
