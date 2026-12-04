package http11

import (
	"bufio"
	"fmt"
	"strings"
	"time"
)

type Response struct {
	Status int
	Reason string
	Header map[string]string
	Body   []byte
}

func (resp *Response) Write(w *bufio.Writer, keepAlive bool) error {
	if resp.Status == 0 {
		resp.Status = 200
	}
	if resp.Reason == "" {
		resp.Reason = reasonPhrase(resp.Status)
	}
	if resp.Header == nil {
		resp.Header = make(map[string]string)
	}
	resp.Header["Date"] = time.Now().UTC().Format(time.RFC1123)
	resp.Header["Server"] = "go-http11-from-scratch"
	resp.Header["Content-Length"] = fmt.Sprintf("%d", len(resp.Body))
	if resp.Header["Content-Type"] == "" {
		resp.Header["Content-Type"] = "text/plain; charset=utf-8"
	}
	if keepAlive {
		resp.Header["Connection"] = "keep-alive"
	} else {
		resp.Header["Connection"] = "close"
	}
	if _, err := fmt.Fprintf(w, "HTTP/1.1 %d %s\r\n", resp.Status, resp.Reason); err != nil {
		return err
	}
	for k, v := range resp.Header {
		if strings.ContainsAny(k+v, "\r\n") {
			continue
		}
		if _, err := fmt.Fprintf(w, "%s: %s\r\n", k, v); err != nil {
			return err
		}
	}
	if _, err := w.WriteString("\r\n"); err != nil {
		return err
	}
	if _, err := w.Write(resp.Body); err != nil {
		return err
	}
	return w.Flush()
}

func reasonPhrase(code int) string {
	switch code {
	case 200:
		return "OK"
	case 201:
		return "Created"
	case 204:
		return "No Content"
	case 400:
		return "Bad Request"
	case 404:
		return "Not Found"
	case 405:
		return "Method Not Allowed"
	case 413:
		return "Payload Too Large"
	case 431:
		return "Request Header Fields Too Large"
	case 500:
		return "Internal Server Error"
	case 501:
		return "Not Implemented"
	case 503:
		return "Service Unavailable"
	default:
		return "Status"
	}
}
