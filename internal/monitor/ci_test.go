package monitor

import "testing"

func TestCIFails(t *testing.T) {
	t.Fatal("checking that CI blocks the merge")
}
