package mihomo

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

const scopedFixtureChild = "NETPILOT_SCOPED_TIMED_FIXTURE_CHILD"

func parallelScopedFixtures() bool {
	return testing.CoverMode() == "" && os.Getenv(scopedFixtureChild) == ""
}

// Each fixture owns process-wide tunnel and DNS state while its real timers
// run. Execute the exact selected leaf with the parent binary's instrumentation.
// Coverage runs keep the fixture and its counters in the parent process.
func runScopedFixtureInChild(t *testing.T, slots chan struct{}) bool {
	t.Helper()
	if !parallelScopedFixtures() {
		return false
	}
	t.Parallel()
	if slots != nil {
		slots <- struct{}{}
		defer func() { <-slots }()
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(t.Name(), "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	args := []string{"-test.run=" + strings.Join(parts, "/"), "-test.v"}
	if deadline, ok := t.Deadline(); ok {
		args = append(args, "-test.timeout="+time.Until(deadline).String())
	}
	cmd := exec.CommandContext(t.Context(), executable, args...)
	cmd.Env = append(os.Environ(), scopedFixtureChild+"=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated fixture: %v\n%s", err, output)
	}
	t.Logf("%s", output)
	return true
}
