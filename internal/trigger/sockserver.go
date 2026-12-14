package trigger

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/ctlbridge"
)

// SocketServer serves ctlbridge.ControlRequest over a local Unix socket
// (0600 in a 0700 directory).
type SocketServer struct {
	svc  *Service
	path string
	ln   net.Listener
	log  func(level, msg string)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Listen starts a SocketServer on ctlbridge.ControlSocketPath(home, cache).
func Listen(home, cache string, svc *Service, log func(level, msg string)) (*SocketServer, error) {
	if log == nil {
		log = func(string, string) {}
	}
	path := ctlbridge.ControlSocketPath(home, cache)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(dir, 0o700)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &SocketServer{svc: svc, path: path, ln: ln, log: log, ctx: ctx, cancel: cancel}
	s.wg.Add(1)
	go s.acceptLoop()
	log("info", "control socket listening on "+path)
	return s, nil
}

// Path returns the Unix socket path.
func (s *SocketServer) Path() string { return s.path }

// Close stops accepting connections, cancels in-flight requests, and removes the socket.
func (s *SocketServer) Close() error {
	s.cancel()
	err := s.ln.Close()
	s.wg.Wait()
	_ = os.Remove(s.path)
	return err
}

func (s *SocketServer) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) && s.ctx.Err() == nil {
				s.log("warning", fmt.Sprintf("control socket accept: %v", err))
			}
			return
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			defer c.Close()
			s.handle(c)
		}(conn)
	}
}

func (s *SocketServer) handle(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	sc := bufio.NewScanner(conn)
	sc.Buffer(nil, 1<<20)
	if !sc.Scan() {
		return
	}
	var req ctlbridge.ControlRequest
	if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
		writeResp(conn, ctlbridge.ControlResponse{OK: false, Error: "invalid request JSON"})
		return
	}
	_ = conn.SetDeadline(time.Time{})

	var err error
	resp := ctlbridge.ControlResponse{OK: true}
	switch req.Method {
	case "trigger":
		resp, err = s.svc.Trigger(s.ctx, Request{
			Feature:        req.Feature,
			Action:         ParseAction(req.Action),
			Device:         req.Device,
			Fallback:       req.Fallback,
			WaitDeviceMS:   req.WaitDeviceMS,
			WaitDeviceSet:  req.WaitDeviceSet,
			TargetLanguage: req.TargetLanguage,
			Deliver:        req.Deliver,
			Source:         req.Source,
			Wait:           req.Wait,
		})
	case "devices":
		resp.Devices, err = s.svc.Devices(s.ctx)
	case "focus":
		resp.Focus, err = s.svc.Focus(s.ctx)
	case "status":
		if !s.svc.cfg.Settings().Trigger.Enabled {
			err = ErrDisabled
		} else {
			resp = s.svc.Status()
		}
	default:
		err = fmt.Errorf("unknown method %q", req.Method)
	}
	if err != nil {
		resp.OK = false
		if resp.Error == "" {
			resp.Error = err.Error()
		}
	}
	writeResp(conn, resp)
}

func writeResp(conn net.Conn, resp ctlbridge.ControlResponse) {
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = json.NewEncoder(conn).Encode(resp)
}
