package ctlbridge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const initLine = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"codex-mcp-client","version":"1"}}}` + "\n"

func shortHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "vm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func pipeBridge(t *testing.T, o BridgeOptions) (io.WriteCloser, *bufio.Reader, chan int) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	o.In, o.Out = inR, outW
	code := make(chan int, 1)
	go func() { code <- RunMCPBridge(o); _ = outW.Close() }()
	t.Cleanup(func() { _ = inW.Close() })
	return inW, bufio.NewReader(outR), code
}

func readJSONLine(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatalf("read response: %v (partial %q)", err, line)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("unmarshal %q: %v", line, err)
	}
	return m
}

func startFakeServer(t *testing.T, sockPath string) (received *[]string, mu *sync.Mutex, closeFn func()) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatal(err)
	}
	var m sync.Mutex
	var lines []string
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					line, err := br.ReadString('\n')
					trimmed := strings.TrimSpace(line)
					if trimmed != "" {
						m.Lock()
						lines = append(lines, trimmed)
						m.Unlock()
						var req struct {
							ID     json.RawMessage `json:"id"`
							Method string          `json:"method"`
						}
						if json.Unmarshal([]byte(trimmed), &req) == nil && hasRequestID(req.ID) {
							switch req.Method {
							case "initialize":
								writeRPCResult(c, req.ID, map[string]any{"protocolVersion": "2025-11-25", "from": "live-init"})
							case "server/discover":
								writeRPCResult(c, req.ID, map[string]any{"supportedVersions": []string{"2026-07-28"}, "from": "live-discover"})
							case "tools/call":
								writeRPCResult(c, req.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": "live-ok"}}})
							default:
								writeRPCResult(c, req.ID, map[string]any{"ok": true, "method": req.Method})
							}
						}
					}
					if err != nil {
						return
					}
				}
			}(nc)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return &lines, &m, func() { _ = ln.Close() }
}

func TestWriteReadStatePermissions(t *testing.T) {
	home := t.TempDir()
	if err := WriteState(home, State{MCP: true, Trigger: false}); err != nil {
		t.Fatal(err)
	}
	st := ReadState(home)
	if !st.MCP || st.Trigger {
		t.Fatalf("got %+v", st)
	}
	dirInfo, err := os.Stat(filepath.Join(home, "run"))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("run dir mode = %o, want 700", dirInfo.Mode().Perm())
	}
	fileInfo, err := os.Stat(StatePath(home))
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm() != 0o600 {
		t.Errorf("mcp.json mode = %o, want 600", fileInfo.Mode().Perm())
	}
}

func TestSocketPathLength(t *testing.T) {
	long := "/Users/" + strings.Repeat("x", 90) + "/Library/Application Support/VoxtMini"
	if p := MCPSocketPath(long, "/c"); p != "/c/mcp.sock" {
		t.Errorf("mcp long = %s", p)
	}
	if p := ControlSocketPath(long, "/c"); p != "/c/control.sock" {
		t.Errorf("control long = %s", p)
	}
	if p := MCPSocketPath("/tmp/v", "/c"); p != "/tmp/v/run/mcp.sock" {
		t.Errorf("mcp short = %s", p)
	}
}

func TestLaunchArgs(t *testing.T) {
	env := []string{"VOXTMINI_BACKGROUND=0", "HOME=/tmp/h", "OPENAI_API_KEY=sk-x", "VOXTMINI_DATA_HOME=/tmp/d", "ACTNOW_FAMILY_DIR=/tmp/f", "PATH=/bin"}
	gotApp := strings.Join(launchArgs(env, "/Applications/VoxtMini.app"), " ")
	wantApp := "-g --env VOXTMINI_BACKGROUND=1 --env HOME=/tmp/h --env VOXTMINI_DATA_HOME=/tmp/d --env ACTNOW_FAMILY_DIR=/tmp/f /Applications/VoxtMini.app"
	if gotApp != wantApp {
		t.Fatalf("with app: %q, want %q", gotApp, wantApp)
	}
	gotBundle := strings.Join(launchArgs(env, ""), " ")
	wantBundle := "-g --env VOXTMINI_BACKGROUND=1 --env HOME=/tmp/h --env VOXTMINI_DATA_HOME=/tmp/d --env ACTNOW_FAMILY_DIR=/tmp/f -b dev.hehehai.voxtmini"
	if gotBundle != wantBundle {
		t.Fatalf("without app: %q, want %q", gotBundle, wantBundle)
	}
}

func TestMCPBridgeOff(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
	}{
		{"initialize", initLine},
		{"tools_call", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if err := WriteState(home, State{MCP: false}); err != nil {
				t.Fatal(err)
			}
			launched := false
			w, r, code := pipeBridge(t, BridgeOptions{Home: home, Launch: func() error { launched = true; return nil }})
			_, _ = w.Write([]byte(tc.line))
			line, _ := r.ReadString('\n')
			if !strings.Contains(line, "MCP server is off") || <-code != 3 || launched {
				t.Fatalf("line=%q launched=%v", line, launched)
			}
		})
	}
}

func TestMCPBridgeOfflinePassiveProbes(t *testing.T) {
	home := shortHome(t)
	tools := json.RawMessage(`[{"name":"voxtmini_overview","description":"Overview","inputSchema":{"type":"object"}}]`)
	if err := WriteState(home, State{
		MCP:          true,
		Version:      "0.1.0-test",
		Instructions: "Start with voxtmini_overview.",
		Tools:        tools,
	}); err != nil {
		t.Fatal(err)
	}
	var launches atomic.Int32
	w, r, code := pipeBridge(t, BridgeOptions{
		Home: home,
		Launch: func() error {
			launches.Add(1)
			return nil
		},
	})

	// 1. initialize (recognized version + unknown version fallback)
	_, _ = w.Write([]byte(initLine))
	m := readJSONLine(t, r)
	res := m["result"].(map[string]any)
	if res["protocolVersion"] != "2025-11-25" || res["instructions"] != "Start with voxtmini_overview." {
		t.Fatalf("initialize result: %v", res)
	}
	info := res["serverInfo"].(map[string]any)
	if info["name"] != "voxtmini" || info["title"] != "VoxtMini" || info["version"] != "0.1.0-test" {
		t.Fatalf("serverInfo: %v", info)
	}
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":10,"method":"initialize","params":{"protocolVersion":"2099-01-01","capabilities":{}}}` + "\n"))
	m = readJSONLine(t, r)
	if m["result"].(map[string]any)["protocolVersion"] != "2025-11-25" {
		t.Fatalf("fallback version: %v", m)
	}

	// 2. notifications
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":99}}` + "\n"))

	// 3. tools/list
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n"))
	m = readJSONLine(t, r)
	gotTools := m["result"].(map[string]any)["tools"].([]any)
	if len(gotTools) != 1 || gotTools[0].(map[string]any)["name"] != "voxtmini_overview" {
		t.Fatalf("tools/list: %v", m)
	}

	// 4. resources/list, resources/templates/list, prompts/list, ping, logging/setLevel
	for _, req := range []struct {
		line string
		key  string
	}{
		{`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`, "resources"},
		{`{"jsonrpc":"2.0","id":4,"method":"resources/templates/list"}`, "resourceTemplates"},
		{`{"jsonrpc":"2.0","id":5,"method":"prompts/list"}`, "prompts"},
		{`{"jsonrpc":"2.0","id":6,"method":"ping"}`, ""},
		{`{"jsonrpc":"2.0","id":7,"method":"logging/setLevel","params":{"level":"info"}}`, ""},
	} {
		_, _ = w.Write([]byte(req.line + "\n"))
		m = readJSONLine(t, r)
		res, ok := m["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s: %v", req.line, m)
		}
		if req.key != "" {
			if arr, ok := res[req.key].([]any); !ok || len(arr) != 0 {
				t.Fatalf("%s: want empty %s, got %v", req.line, req.key, res)
			}
		}
	}

	// 5. SEP-2575 server/discover
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":8,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}` + "\n"))
	m = readJSONLine(t, r)
	res = m["result"].(map[string]any)
	if res["resultType"] != "complete" || res["instructions"] != "Start with voxtmini_overview." {
		t.Fatalf("discover: %v", res)
	}
	meta := res["_meta"].(map[string]any)
	sinfo := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
	if sinfo["name"] != "voxtmini" || sinfo["version"] != "0.1.0-test" {
		t.Fatalf("discover serverInfo: %v", sinfo)
	}

	_ = w.Close()
	if c := <-code; c != 0 {
		t.Fatalf("exit code %d, want 0", c)
	}
	if n := launches.Load(); n != 0 {
		t.Fatalf("launches=%d, want 0", n)
	}
}

func TestMCPBridgeLazyLaunchAndReplay(t *testing.T) {
	home := shortHome(t)
	if err := WriteState(home, State{MCP: true, Version: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	sock := MCPSocketPath(home, "")
	var (
		received *[]string
		mu       *sync.Mutex
		launches atomic.Int32
	)
	w, r, code := pipeBridge(t, BridgeOptions{
		Home: home,
		Wait: 5 * time.Second,
		Launch: func() error {
			launches.Add(1)
			received, mu, _ = startFakeServer(t, sock)
			return nil
		},
	})

	_, _ = w.Write([]byte(initLine))
	m := readJSONLine(t, r)
	if m["id"].(float64) != 1 || m["result"] == nil {
		t.Fatalf("offline init: %v", m)
	}
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	if launches.Load() != 0 {
		t.Fatalf("launched during handshake: %d", launches.Load())
	}

	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"))
	m = readJSONLine(t, r)
	if m["id"].(float64) != 2 || m["result"] == nil {
		t.Fatalf("tools/call reply: %v", m)
	}
	if launches.Load() != 1 {
		t.Fatalf("launches=%d, want 1", launches.Load())
	}

	_ = w.Close()
	if c := <-code; c != 0 {
		t.Fatalf("exit code %d, want 0", c)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*received) < 4 {
		t.Fatalf("server received %v", *received)
	}
	if (*received)[0] != Hello ||
		!strings.Contains((*received)[1], `"method":"initialize"`) ||
		!strings.Contains((*received)[2], `"method":"notifications/initialized"`) ||
		!strings.Contains((*received)[3], `"method":"tools/call"`) {
		t.Fatalf("unexpected replay sequence: %v", *received)
	}
}

func TestMCPBridgeDirectCallWithoutInit(t *testing.T) {
	home := shortHome(t)
	if err := WriteState(home, State{MCP: true}); err != nil {
		t.Fatal(err)
	}
	sock := MCPSocketPath(home, "")
	var (
		received *[]string
		mu       *sync.Mutex
		launches atomic.Int32
	)
	w, r, code := pipeBridge(t, BridgeOptions{
		Home: home,
		Wait: 5 * time.Second,
		Launch: func() error {
			launches.Add(1)
			received, mu, _ = startFakeServer(t, sock)
			return nil
		},
	})
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"))
	m := readJSONLine(t, r)
	if m["id"].(float64) != 9 || m["result"] == nil || launches.Load() != 1 {
		t.Fatalf("reply=%v launches=%d", m, launches.Load())
	}
	_ = w.Close()
	<-code
	mu.Lock()
	defer mu.Unlock()
	if len(*received) != 2 || (*received)[0] != Hello || !strings.Contains((*received)[1], `"method":"tools/call"`) {
		t.Fatalf("received %v", *received)
	}
}

func TestMCPBridgeMissingDataFolderSkipsLaunch(t *testing.T) {
	home := shortHome(t)
	if err := WriteState(home, State{MCP: true, Version: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "UnmountedDrive", "VoxtMini")
	locJSON, _ := json.Marshal(map[string]string{"dir": missing})
	if err := os.WriteFile(filepath.Join(home, "location.json"), locJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	var launches atomic.Int32
	w, r, code := pipeBridge(t, BridgeOptions{
		Home: home,
		Launch: func() error {
			launches.Add(1)
			return nil
		},
	})

	_, _ = w.Write([]byte(initLine))
	_ = readJSONLine(t, r)
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"))
	m := readJSONLine(t, r)
	errObj, ok := m["error"].(map[string]any)
	if !ok || !strings.Contains(errObj["message"].(string), missing) || !strings.Contains(errObj["message"].(string), "not available") {
		t.Fatalf("expected missing folder error, got %v", m)
	}
	if launches.Load() != 0 {
		t.Fatalf("launches=%d, want 0", launches.Load())
	}

	// Standby loop stays alive: ping still succeeds without launching.
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"method":"ping"}` + "\n"))
	m = readJSONLine(t, r)
	if m["id"].(float64) != 3 || m["result"] == nil || launches.Load() != 0 {
		t.Fatalf("ping after missing folder: %v launches=%d", m, launches.Load())
	}

	// Corrupt location.json also refuses to launch.
	if err := os.WriteFile(filepath.Join(home, "location.json"), []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"))
	m = readJSONLine(t, r)
	errObj, ok = m["error"].(map[string]any)
	if !ok || !strings.Contains(errObj["message"].(string), "cannot be read") || launches.Load() != 0 {
		t.Fatalf("corrupt location.json: %v launches=%d", m, launches.Load())
	}

	_ = w.Close()
	if c := <-code; c != 0 {
		t.Fatalf("exit code %d, want 0", c)
	}
}

func TestMCPBridgeExistingDataFolderLaunches(t *testing.T) {
	home := shortHome(t)
	if err := WriteState(home, State{MCP: true}); err != nil {
		t.Fatal(err)
	}
	mounted := t.TempDir()
	locJSON, _ := json.Marshal(map[string]string{"dir": mounted})
	if err := os.WriteFile(filepath.Join(home, "location.json"), locJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	sock := MCPSocketPath(home, "")
	var launches atomic.Int32
	w, r, code := pipeBridge(t, BridgeOptions{
		Home: home,
		Wait: 5 * time.Second,
		Launch: func() error {
			launches.Add(1)
			startFakeServer(t, sock)
			return nil
		},
	})
	_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n"))
	m := readJSONLine(t, r)
	if m["result"] == nil || launches.Load() != 1 {
		t.Fatalf("reply=%v launches=%d", m, launches.Load())
	}
	_ = w.Close()
	if c := <-code; c != 0 {
		t.Fatalf("exit code %d, want 0", c)
	}
}

func TestMCPBridgePipelinedStdinNoLostBytes(t *testing.T) {
	home := shortHome(t)
	if err := WriteState(home, State{MCP: true, Version: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	sock := MCPSocketPath(home, "")
	var launches atomic.Int32
	pipelined := initLine +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"voxtmini_overview","arguments":{}}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"ping"}` + "\n"

	var out bytes.Buffer
	code := RunMCPBridge(BridgeOptions{
		Home: home,
		Wait: 5 * time.Second,
		In:   strings.NewReader(pipelined),
		Out:  &out,
		Launch: func() error {
			launches.Add(1)
			startFakeServer(t, sock)
			return nil
		},
	})
	if code != 0 || launches.Load() != 1 {
		t.Fatalf("code=%d launches=%d out=%q", code, launches.Load(), out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 responses (init, tools/call, pipelined ping), got %d: %q", len(lines), out.String())
	}
	for i, wantID := range []float64{1, 2, 3} {
		var m map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &m); err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		if m["id"].(float64) != wantID || m["result"] == nil {
			t.Fatalf("line %d: want id=%v result, got %v", i, wantID, m)
		}
	}
}

func TestMCPBridgeAutoLaunchAndSelfTest(t *testing.T) {
	home := t.TempDir()
	if err := WriteState(home, State{MCP: true}); err != nil {
		t.Fatal(err)
	}
	sock := MCPSocketPath(home, "")
	var ln net.Listener
	launched := false
	launch := func() error {
		launched = true
		var err error
		ln, err = net.Listen("unix", sock)
		if err != nil {
			return err
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					defer c.Close()
					sc := bufio.NewScanner(c)
					if !sc.Scan() || sc.Text() != Hello {
						return
					}
					for sc.Scan() {
						var req struct {
							ID     json.RawMessage `json:"id"`
							Method string          `json:"method"`
						}
						if json.Unmarshal(sc.Bytes(), &req) != nil || len(req.ID) == 0 {
							continue
						}
						switch req.Method {
						case "initialize":
							_, _ = c.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-11-25","capabilities":{}}}` + "\n"))
						case "tools/list":
							_, _ = c.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"},{"name":"b"}]}}` + "\n"))
						}
					}
				}(c)
			}
		}()
		return nil
	}
	t.Cleanup(func() {
		if ln != nil {
			_ = ln.Close()
		}
	})

	summary, err := SelfTest(BridgeOptions{Home: home, Launch: launch, Wait: 2 * time.Second})
	if err != nil {
		t.Fatalf("SelfTest: %v", err)
	}
	if !launched || !strings.Contains(summary, "2 tools") {
		t.Fatalf("launched=%v summary=%q", launched, summary)
	}
}

func TestCallControlOffAndConnected(t *testing.T) {
	home := t.TempDir()
	launched := false
	_, err := CallControl(ControlOptions{Home: home, Launch: func() error { launched = true; return nil }}, ControlRequest{Method: "status"})
	if err != ErrTriggerOff || launched {
		t.Fatalf("off: err=%v launched=%v", err, launched)
	}

	if err := WriteState(home, State{Trigger: true}); err != nil {
		t.Fatal(err)
	}
	sock := ControlSocketPath(home, "")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		sc := bufio.NewScanner(c)
		if sc.Scan() {
			var req ControlRequest
			_ = json.Unmarshal(sc.Bytes(), &req)
			b, _ := json.Marshal(ControlResponse{OK: true, State: "idle", Feature: req.Feature})
			_, _ = c.Write(append(b, '\n'))
		}
	}()

	resp, err := CallControl(ControlOptions{Home: home}, ControlRequest{Method: "status"})
	if err != nil || !resp.OK || resp.State != "idle" {
		t.Fatalf("connected: resp=%+v err=%v", resp, err)
	}
}
