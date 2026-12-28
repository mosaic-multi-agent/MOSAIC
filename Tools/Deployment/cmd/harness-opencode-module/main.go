// Command harness-opencode-module is the reference external harness module. It serves the
// OpenCode harness over the protocol described in docs/external-protocol.md, reading one JSON
// request per line from stdin and writing one JSON response per line to stdout.
//
// The module answers with the built-in OpenCode module, so both share their source. It reads
// HarnessInjections.md and HarnessInjectionsOrchestrator.md from the folder of its own
// executable when the harness text is requested. It exits when stdin is closed.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"mosaic-deploy/internal/harness/builtin/opencode"
	"mosaic-deploy/internal/harness/injectionfile"
)

// protocolVersion is the version this server speaks.
const protocolVersion = "3.0"

func main() {
	// The harness text is read per "injections" request, so the module carries none.
	mod, err := opencode.NewWithContent(injectionfile.HarnessContent{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "harness-opencode-module: init: %v\n", err)
		os.Exit(1)
	}

	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)

	for {
		var req wireRequest
		if err := dec.Decode(&req); err != nil {
			// stdin closed: host process went away, terminate cleanly.
			os.Exit(0)
		}

		if err := enc.Encode(handleRequest(mod, req)); err != nil {
			fmt.Fprintf(os.Stderr, "harness-opencode-module: write response: %v\n", err)
			os.Exit(1)
		}
	}
}
