package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type exitIPTransport func(*http.Request) (*http.Response, error)

func (f exitIPTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchEgressIP(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		calls := 0
		client := &http.Client{Transport: exitIPTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			body := `{"ip":"203.0.113.4"}`
			if fallback {
				body = "203.0.113.4\n"
				if calls == 1 {
					body = "invalid IP"
				}
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		ip, err := fetchEgressIP(context.Background(), client)
		if err != nil || ip != "203.0.113.4" || fallback && calls != 2 {
			t.Fatalf("ip=%q calls=%d err=%v", ip, calls, err)
		}
	}
}
