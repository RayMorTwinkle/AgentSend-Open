package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise both the interactive client and the MCP host entry points through
// real child processes. Every process uses the same isolated local mailbox.
func TestStdioClientAndHostAdapter(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "agentsend-open")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building CLI: %v\n%s", err, output)
	}
	t.Setenv("AGENTSEND_OPEN_HOME", filepath.Join(dir, "mailbox"))
	t.Setenv("AGENTSEND_OPEN_AS", "stdio-test")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	var output bytes.Buffer
	if err := run(ctx, []string{"--backend-bin", bin, "call", "whoami"}, &output); err != nil {
		t.Fatal(err)
	}
	var identity struct{ Alias string }
	if err := json.Unmarshal(output.Bytes(), &identity); err != nil || identity.Alias != "stdio-test" {
		t.Fatalf("identity: %s, %v", &output, err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "integration-test", Version: "1"}, nil)
	cmd := exec.CommandContext(ctx, bin, "--backend-bin", bin, "mcp")
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "whoami", Arguments: object{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || result.StructuredContent.(object)["alias"] != identity.Alias {
		t.Fatal(result)
	}
}
