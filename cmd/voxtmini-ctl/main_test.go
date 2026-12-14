package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"strings"
	"testing"

	"github.com/hehehai/VoxtMini/internal/ctlbridge"
)

func TestCLIHelpAndErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--help"}, t.TempDir(), "", nil, &out, &errOut); code != 0 {
		t.Fatalf("help exit=%d", code)
	}
	if !strings.Contains(out.String(), "voxtmini-ctl trigger") {
		t.Fatalf("help output: %q", out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := run([]string{"bogus"}, t.TempDir(), "", nil, &out, &errOut); code != 2 {
		t.Fatalf("unknown cmd exit=%d, want 2", code)
	}

	out.Reset()
	errOut.Reset()
	if code := run([]string{"status", "--json"}, t.TempDir(), "", nil, &out, &errOut); code != 1 {
		t.Fatalf("disabled status exit=%d, want 1", code)
	}
	var resp ctlbridge.ControlResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil || resp.OK || resp.Error == "" {
		t.Fatalf("disabled status json: %q err=%v", out.String(), err)
	}
}

func TestCLITriggerDevicesStatus(t *testing.T) {
	home := t.TempDir()
	if err := ctlbridge.WriteState(home, ctlbridge.State{Trigger: true}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", ctlbridge.ControlSocketPath(home, ""))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	triggers := make(chan ctlbridge.ControlRequest, 2)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				if !sc.Scan() {
					return
				}
				var req ctlbridge.ControlRequest
				_ = json.Unmarshal(sc.Bytes(), &req)
				var resp ctlbridge.ControlResponse
				switch req.Method {
				case "devices":
					resp = ctlbridge.ControlResponse{OK: true, Devices: []ctlbridge.DeviceInfo{
						{ID: "usb-1", Name: "MyMic", Transport: "usb", Default: true},
					}}
				case "status":
					resp = ctlbridge.ControlResponse{OK: true, State: "idle"}
				case "focus":
					resp = ctlbridge.ControlResponse{OK: true, Focus: &ctlbridge.FocusInfo{
						PID: 42, App: "Notes", BundleID: "com.apple.Notes", Role: "AXTextArea", Editable: true,
					}}
				case "trigger":
					triggers <- req
					resp = ctlbridge.ControlResponse{
						OK: true, SessionID: "s1", Feature: req.Feature, State: "recording",
						Focus: &ctlbridge.FocusInfo{PID: 42, App: "Notes", Editable: true},
					}
				}
				b, _ := json.Marshal(resp)
				_, _ = c.Write(append(b, '\n'))
			}(c)
		}
	}()

	var out, errOut bytes.Buffer
	if code := run([]string{"devices", "--json"}, home, "", nil, &out, &errOut); code != 0 {
		t.Fatalf("devices exit=%d err=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"usb-1"`) {
		t.Fatalf("devices json: %s", out.String())
	}

	out.Reset()
	if code := run([]string{"status"}, home, "", nil, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "idle" {
		t.Fatalf("status exit=%d out=%q", code, out.String())
	}

	out.Reset()
	if code := run([]string{"focus"}, home, "", nil, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "editable\tNotes (AXTextArea)" {
		t.Fatalf("focus exit=%d out=%q err=%s", code, out.String(), errOut.String())
	}

	out.Reset()
	if code := run([]string{"focus", "--json"}, home, "", nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), `"editable":true`) {
		t.Fatalf("focus json exit=%d out=%q err=%s", code, out.String(), errOut.String())
	}

	out.Reset()
	if code := run([]string{"trigger", "transcribe", "--action", "start", "--device", "usb-1", "--wait-device", "500", "--json"}, home, "", nil, &out, &errOut); code != 0 {
		t.Fatalf("trigger exit=%d err=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"recording"`) || !strings.Contains(out.String(), `"editable":true`) {
		t.Fatalf("trigger json: %s", out.String())
	}

	if req := <-triggers; req.Action != "start" || req.Feature != "transcribe" || req.Device != "usb-1" || !req.WaitDeviceSet || req.WaitDeviceMS != 500 || req.Source != "voxtmini-ctl" {
		t.Fatalf("trigger request = %+v", req)
	}
	out.Reset()
	if code := run([]string{"trigger", "stop", "--wait", "--action", "start", "--wait-device", "0"}, home, "", nil, &out, &errOut); code != 0 || out.String() != "recording (s1)\n" {
		t.Fatalf("stop: exit=%d output=%q", code, out.String())
	}
	if req := <-triggers; req.Action != "stop" || req.Feature != "" || !req.Wait || !req.WaitDeviceSet || req.WaitDeviceMS != 0 {
		t.Fatalf("stop request = %+v", req)
	}
}
