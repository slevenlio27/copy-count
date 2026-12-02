package app

import "testing"

func TestPanelURL(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		":8080":          "http://127.0.0.1:8080",
		"0.0.0.0:9000":   "http://127.0.0.1:9000",
		"[::]:8080":      "http://127.0.0.1:8080",
		"[::1]:8080":     "http://[::1]:8080",
		"192.168.1.5:80": "http://192.168.1.5:80",
	} {
		if got := PanelURL(in); got != want {
			t.Errorf("%s: %s != %s", in, got, want)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for in, want := range map[string]bool{"127.0.0.1:8080": true, "localhost:80": true, "[::1]:8080": true, ":8080": false, "0.0.0.0:80": false, "192.168.1.5:80": false, "basura": false} {
		if got := IsLoopback(in); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}
