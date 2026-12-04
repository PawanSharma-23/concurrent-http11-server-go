package http11

import (
	"bufio"
	"strings"
	"testing"
)

func TestReadRequest(t *testing.T) {
	input := "POST /echo HTTP/1.1\r\nHost: localhost\r\nContent-Length: 4\r\n\r\ntest"
	req, err := ReadRequest(bufio.NewReader(strings.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" || req.Target != "/echo" || string(req.Body) != "test" {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestReadRequestRejectsMissingHost(t *testing.T) {
	_, err := ReadRequest(bufio.NewReader(strings.NewReader("GET / HTTP/1.1\r\n\r\n")))
	if err == nil {
		t.Fatal("expected missing Host to fail")
	}
}

func TestReadRequestRejectsChunked(t *testing.T) {
	input := "POST / HTTP/1.1\r\nHost: localhost\r\nTransfer-Encoding: chunked\r\n\r\n"
	_, err := ReadRequest(bufio.NewReader(strings.NewReader(input)))
	if err != ErrUnsupportedTE {
		t.Fatalf("got %v, want ErrUnsupportedTE", err)
	}
}
