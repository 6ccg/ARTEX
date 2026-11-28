package netroute

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestForwardingMustRemainDisabled(t *testing.T) {
	for _, test := range []struct {
		name string
		v4   string
		v6   string
		fail bool
	}{
		{"disabled", "0\n", "0\n", false},
		{"IPv4 enabled", "1\n", "0\n", true},
		{"IPv6 enabled", "0\n", "1\n", true},
		{"missing value", "", "0\n", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := requireForwardingDisabled(func(path string) ([]byte, error) {
				if strings.Contains(path, "ipv4") {
					return []byte(test.v4), nil
				}
				return []byte(test.v6), nil
			})
			if (err != nil) != test.fail {
				t.Fatalf("requireForwardingDisabled() = %v, want failure %v", err, test.fail)
			}
		})
	}
}

func TestForwardingCheckFailsClosedOnReadError(t *testing.T) {
	err := requireForwardingDisabled(func(string) ([]byte, error) {
		return nil, os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected a wrapped permission error, got %v", err)
	}
}
