package main

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
)

// TestMain: by default a stale sample root fails TestSampleRootFresh (the tests never rewrite committed files).
// With CMCP_REBUILD_SAMPLE=1 the root is rebuilt from the repo before the tests run.
func TestMain(m *testing.M) {
	if os.Getenv("CMCP_REBUILD_SAMPLE") == "1" {
		if out, err := exec.Command("sh", "../../../../hostroot-sample/build.sh").CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "rebuilding the sample root failed: %v\n%s", err, out)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}
