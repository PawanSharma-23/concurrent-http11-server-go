package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PawanSharma-23/http11-server-go/internal/http11"
)

type Handler func(*http11.Request) *http11.Response

type Config struct {
	Addr         string
	Workers      int
	QueueSize    int
	IdleTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
}

type Server struct {
	cfg         Config
	listener    net.Listener
	jobs        chan net.Conn
	workers     sync.WaitGroup
	connections sync.WaitGroup
	mu          sync.Mutex
	conns       map[net.Conn]struct{}
	routes      map[string]Handler
	stats       Counters
	closeOnce   sync.Once
}

func New(cfg Config) *Server {
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 200
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = cfg.Workers * 2
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 30 * time.Second
	}
	if cfg.ReadTimeout <= 0 {
		cfg.ReadTimeout = 10 * time.Second
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = 10 * time.Second
	}
	s := &Server{cfg: cfg, jobs: make(chan net.Conn, cfg.QueueSize), conns: make(map[net.Conn]struct{}), routes: make(map[string]Handler)}
	s.routes["GET /"] = func(*http11.Request) *http11.Response { return text(200, "Concurrent HTTP/1.1 server\n") }
	s.routes["GET /health"] = func(*http11.Request) *http11.Response { return jsonResponse(200, map[string]string{"status": "ok"}) }
	s.routes["GET /stats"] = func(*http11.Request) *http11.Response { return jsonResponse(200, s.stats.Snapshot()) }
	s.routes["POST /echo"] = func(r *http11.Request) *http11.Response {
		return &http11.Response{Status: 200, Header: map[string]string{"Content-Type": "application/octet-stream"}, Body: r.Body}
	}
	return s
}

func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	s.listener = ln
	for i := 0; i < s.cfg.Workers; i++ {
		s.workers.Add(1)
		go s.worker()
	}
	log.Printf("HTTP/1.1 server listening on %s with %d workers", ln.Addr(), s.cfg.Workers)
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			close(s.jobs)
			s.workers.Wait()
			return err
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.stats.TotalConnections.Add(1)
		select {
		case s.jobs <- conn:
		default:
			s.stats.TotalErrors.Add(1)
			deleteConn := func() { s.mu.Lock(); delete(s.conns, conn); s.mu.Unlock() }
			_ = writeBusy(conn)
			_ = conn.Close()
			deleteConn()
		}
	}
	close(s.jobs)
	s.workers.Wait()
	return nil
}

func (s *Server) worker() {
	defer s.workers.Done()
	for conn := range s.jobs {
		s.handleConnection(conn)
	}
}

func (s *Server) handleConnection(conn net.Conn) {
	defer func() { _ = conn.Close(); s.mu.Lock(); delete(s.conns, conn); s.mu.Unlock() }()
	s.stats.ActiveConnections.Add(1)
	defer s.stats.ActiveConnections.Add(-1)
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(s.cfg.IdleTimeout))
		req, err := http11.ReadRequest(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			s.stats.TotalErrors.Add(1)
			status := 400
			if errors.Is(err, http11.ErrBodyTooLarge) {
				status = 413
			}
			if errors.Is(err, http11.ErrHeaderTooLarge) {
				status = 431
			}
			if errors.Is(err, http11.ErrUnsupportedTE) {
				status = 501
			}
			_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
			_ = (&http11.Response{Status: status, Body: []byte(http11Error(status) + "\n")}).Write(writer, false)
			return
		}
		s.stats.TotalRequests.Add(1)
		keepAlive := !strings.EqualFold(req.Header["Connection"], "close")
		resp := s.dispatch(req)
		if resp == nil {
			resp = text(500, "internal server error\n")
			s.stats.TotalErrors.Add(1)
		}
		if req.Method == "HEAD" {
			resp.Body = nil
		}
		if req.Method != "GET" && req.Method != "HEAD" && req.Method != "POST" {
			resp = text(405, "method not allowed\n")
			resp.Header = map[string]string{"Allow": "GET, HEAD, POST"}
			keepAlive = false
		}
		_ = conn.SetWriteDeadline(time.Now().Add(s.cfg.WriteTimeout))
		if err := resp.Write(writer, keepAlive); err != nil {
			s.stats.TotalErrors.Add(1)
			return
		}
		if !keepAlive {
			return
		}
	}
}

func (s *Server) dispatch(req *http11.Request) *http11.Response {
	if req.Method != "GET" && req.Method != "HEAD" && req.Method != "POST" {
		return text(405, "method not allowed\n")
	}
	u, err := url.ParseRequestURI(req.Target)
	if err != nil {
		return text(400, "bad request target\n")
	}
	h := s.routes[req.Method+" "+u.Path]
	if h == nil && req.Method == "HEAD" {
		h = s.routes["GET "+u.Path]
	}
	if h == nil {
		return text(404, "not found\n")
	}
	return h(req)
}

// Shutdown stops accepting new connections and allows queued/active requests
// to finish. ctx expiry force-closes remaining connections.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.listener == nil {
		return nil
	}
	s.closeOnce.Do(func() { _ = s.listener.Close() })
	done := make(chan struct{})
	go func() { s.connections.Wait(); close(done) }()
	// ListenAndServe's workers drain the queue after listener closure. Wait for
	// worker completion indirectly by polling active connections and queue.
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		active := len(s.conns)
		s.mu.Unlock()
		if active == 0 && len(s.jobs) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			s.mu.Lock()
			for c := range s.conns {
				_ = c.Close()
			}
			s.mu.Unlock()
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Server) Stats() Snapshot { return s.stats.Snapshot() }
func text(code int, body string) *http11.Response {
	return &http11.Response{Status: code, Body: []byte(body)}
}
func jsonResponse(code int, v any) *http11.Response {
	b, _ := json.Marshal(v)
	return &http11.Response{Status: code, Header: map[string]string{"Content-Type": "application/json"}, Body: b}
}
func http11Error(code int) string {
	switch code {
	case 413:
		return "payload too large"
	case 431:
		return "request headers too large"
	case 501:
		return "transfer encoding not implemented"
	default:
		return "bad request"
	}
}
func writeBusy(c net.Conn) error {
	_, err := fmt.Fprint(c, "HTTP/1.1 503 Service Unavailable\r\nConnection: close\r\nContent-Length: 12\r\nContent-Type: text/plain\r\n\r\nserver busy\n")
	return err
}
