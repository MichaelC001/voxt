// Command voxtmini-ctl is the lightweight helper CLI and MCP stdio bridge
// bundled inside VoxtMini.app/Contents/Resources/ctl/voxtmini-ctl. It
// imports only the Go standard library and internal/ctlbridge (no UI,
// MyGo, or SQLite) so each process stays a few MB.
//
// Usage:
//
//	voxtmini-ctl mcp [--self-test]
//	voxtmini-ctl trigger <transcribe|translate|rewrite|stop|cancel> [flags]
//	voxtmini-ctl devices [--json]
//	voxtmini-ctl status [--json]
//	voxtmini-ctl focus [--json]
package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hehehai/VoxtMini/internal/ctlbridge"
)

func main() {
	home, cache, err := ctlbridge.DefaultDirs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "voxtmini-ctl: %v\n", err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], home, cache, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, home, cache string, in io.Reader, out, errOut io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printUsage(out)
		return 0
	}
	switch args[0] {
	case "mcp":
		return runMCP(args[1:], home, cache, in, out, errOut)
	case "trigger", "devices", "status", "focus":
		return runControl(args[0], args[1:], ctlbridge.ControlOptions{Home: home, Cache: cache}, out, errOut)
	default:
		fmt.Fprintf(errOut, "voxtmini-ctl: unknown command %q\n", args[0])
		printUsage(errOut)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `Usage:
  voxtmini-ctl mcp [--self-test]
  voxtmini-ctl trigger <transcribe|translate|rewrite|stop|cancel> [flags]
  voxtmini-ctl devices [--json]
  voxtmini-ctl status [--json]
  voxtmini-ctl focus [--json]

Trigger flags:
  --action <toggle|start|stop|cancel>
  --device <uid|name|transport>
  --fallback <default|fail>
  --wait-device <ms>
  --to <lang>
  --deliver <cursor|clipboard|card>
  --source <name>
  --wait
  --json`)
}

func runMCP(args []string, home, cache string, in io.Reader, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(errOut)
	selfTest := fs.Bool("self-test", false, "run an MCP initialize + tools/list self-test")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	opts := ctlbridge.BridgeOptions{Home: home, Cache: cache, In: in, Out: out}
	if *selfTest {
		summary, err := ctlbridge.SelfTest(opts)
		if err != nil {
			fmt.Fprintf(errOut, "voxtmini-ctl: %v\n", err)
			return 1
		}
		fmt.Fprintln(out, summary)
		return 0
	}
	return ctlbridge.RunMCPBridge(opts)
}

func runControl(method string, args []string, opts ctlbridge.ControlOptions, out, errOut io.Writer) int {
	fs := flag.NewFlagSet(method, flag.ContinueOnError)
	fs.SetOutput(errOut)
	req := ctlbridge.ControlRequest{Method: method}
	var target string
	if method == "trigger" {
		if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
			printUsage(out)
			return 0
		}
		target, args = strings.ToLower(strings.TrimSpace(args[0])), args[1:]
		fs.StringVar(&req.Action, "action", "", "toggle, start, stop, or cancel")
		fs.StringVar(&req.Device, "device", "", "microphone UID, name, or transport")
		fs.StringVar(&req.Fallback, "fallback", "", "default or fail")
		fs.IntVar(&req.WaitDeviceMS, "wait-device", -1, "ms to wait for device to appear (0-3000)")
		fs.StringVar(&req.TargetLanguage, "to", "", "target language for translate")
		fs.StringVar(&req.Deliver, "deliver", "", "cursor, clipboard, or card")
		fs.StringVar(&req.Source, "source", "voxtmini-ctl", "caller identifier")
		fs.BoolVar(&req.Wait, "wait", false, "wait until the session ends")
	}
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if method == "trigger" {
		req.WaitDeviceSet = req.WaitDeviceMS >= 0
		req.WaitDeviceMS = max(req.WaitDeviceMS, 0)
		switch target {
		case "transcribe", "translate", "rewrite":
			req.Feature = target
			req.Action = cmp.Or(req.Action, "toggle")
		case "stop", "cancel":
			req.Action = target
		default:
			fmt.Fprintf(errOut, "voxtmini-ctl: unknown trigger target %q (expected transcribe, translate, rewrite, stop, or cancel)\n", target)
			return 2
		}
	}
	resp, err := ctlbridge.CallControl(opts, req)
	if err != nil {
		resp = ctlbridge.ControlResponse{Error: err.Error()}
	}
	if *asJSON {
		_ = json.NewEncoder(out).Encode(resp)
	} else if !resp.OK {
		fmt.Fprintf(errOut, "voxtmini-ctl: %s\n", resp.Error)
	} else {
		printControl(out, method, resp)
	}
	if !resp.OK {
		return 1
	}
	return 0
}

func printControl(out io.Writer, method string, resp ctlbridge.ControlResponse) {
	switch method {
	case "trigger":
		if resp.Text != "" {
			fmt.Fprintln(out, resp.Text)
		} else {
			fmt.Fprintf(out, "%s (%s)\n", resp.State, resp.SessionID)
		}
	case "status":
		if resp.Device != nil && resp.Device.Name != "" {
			fmt.Fprintf(out, "%s (%s)\n", resp.State, resp.Device.Name)
		} else {
			fmt.Fprintln(out, resp.State)
		}
	case "devices":
		for _, d := range resp.Devices {
			def := ""
			if d.Default {
				def = " [default]"
			}
			tr := ""
			if d.Transport != "" {
				tr = " (" + d.Transport + ")"
			}
			fmt.Fprintf(out, "%s\t%s%s%s\n", d.ID, d.Name, tr, def)
		}
	case "focus":
		printFocus(out, resp.Focus)
	}
}

func printFocus(out io.Writer, focus *ctlbridge.FocusInfo) {
	if focus == nil {
		fmt.Fprintln(out, "not-editable")
		return
	}
	state := "not-editable"
	if focus.Editable {
		state = "editable"
	}
	app := cmp.Or(focus.App, focus.BundleID)
	switch {
	case app != "" && focus.Role != "":
		fmt.Fprintf(out, "%s\t%s (%s)\n", state, app, focus.Role)
	case app != "":
		fmt.Fprintf(out, "%s\t%s\n", state, app)
	case focus.Role != "":
		fmt.Fprintf(out, "%s\t%s\n", state, focus.Role)
	default:
		fmt.Fprintln(out, state)
	}
}
