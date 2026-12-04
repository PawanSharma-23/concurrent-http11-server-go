package http11

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"strconv"
	"strings"
)

const (
	MaxRequestLineBytes = 8 << 10
	MaxHeaderBytes      = 32 << 10
	MaxBodyBytes        = 1 << 20
)

var (
	ErrBadRequest     = errors.New("malformed HTTP request")
	ErrHeaderTooLarge = errors.New("request headers too large")
	ErrBodyTooLarge   = errors.New("request body too large")
	ErrUnsupportedTE  = errors.New("transfer encoding is not supported")
)

type Request struct {
	Method  string
	Target  string
	Version string
	Header  map[string]string
	Body    []byte
}

// ReadRequest parses one HTTP/1.1 request from r. It intentionally supports
// Content-Length bodies and rejects transfer encodings it does not implement.
func ReadRequest(r *bufio.Reader) (*Request, error) {
	line, err := readLine(r, MaxRequestLineBytes)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(line, " ")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] != "HTTP/1.1" {
		return nil, ErrBadRequest
	}
	if strings.ContainsAny(parts[1], "\r\n\x00") {
		return nil, ErrBadRequest
	}

	req := &Request{Method: parts[0], Target: parts[1], Version: parts[2], Header: make(map[string]string)}
	total := 0
	for {
		line, err = readLine(r, MaxHeaderBytes-total)
		if err != nil {
			return nil, err
		}
		total += len(line) + 2
		if total > MaxHeaderBytes {
			return nil, ErrHeaderTooLarge
		}
		if line == "" {
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			return nil, ErrBadRequest
		} // obsolete folding
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, ErrBadRequest
		}
		key := textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(k))
		value := strings.TrimSpace(v)
		if strings.ContainsAny(value, "\r\n\x00") {
			return nil, ErrBadRequest
		}
		if old, exists := req.Header[key]; exists {
			req.Header[key] = old + ", " + value
		} else {
			req.Header[key] = value
		}
	}
	if req.Header["Host"] == "" {
		return nil, ErrBadRequest
	}
	if te := strings.ToLower(req.Header["Transfer-Encoding"]); te != "" && te != "identity" {
		return nil, ErrUnsupportedTE
	}
	if cl := req.Header["Content-Length"]; cl != "" {
		n, err := strconv.ParseInt(cl, 10, 64)
		if err != nil || n < 0 {
			return nil, ErrBadRequest
		}
		if n > MaxBodyBytes {
			return nil, ErrBodyTooLarge
		}
		req.Body = make([]byte, int(n))
		if _, err := io.ReadFull(r, req.Body); err != nil {
			return nil, ErrBadRequest
		}
	}
	return req, nil
}

func readLine(r *bufio.Reader, limit int) (string, error) {
	if limit <= 0 {
		return "", ErrHeaderTooLarge
	}
	var b strings.Builder
	for {
		frag, more, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		if b.Len()+len(frag) > limit {
			return "", ErrHeaderTooLarge
		}
		b.Write(frag)
		if !more {
			break
		}
	}
	line := b.String()
	if strings.ContainsRune(line, '\x00') {
		return "", fmt.Errorf("%w: NUL byte", ErrBadRequest)
	}
	return line, nil
}
