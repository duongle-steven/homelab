package e2e

import (
	"net"
	"os/exec"
	"testing"
)

// A refused connection is not a drop: the probe counts only curl's timeout (exit 28), so a modem refusing the port
// probed fails NodeEgressFamily instead of passing it with no rule (the final review)
func TestProbeDropped(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	listener.Close() // the port now refuses
	out, _ := exec.Command("sh", "-c", probeCommand("127.0.0.1", port)).CombinedOutput()
	if probeDropped(string(out)) {
		t.Errorf("a refused connection counted as dropped: %q", out)
	}
	if !probeDropped("exit=28") {
		t.Error("curl's timeout not counted as dropped")
	}
}
