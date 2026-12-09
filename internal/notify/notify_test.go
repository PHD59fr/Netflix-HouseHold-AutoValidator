package notify

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSend(t *testing.T) {
	got := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- r.Method + " " + string(body)
	}))
	defer server.Close()

	Send(server.URL, "hello")
	if message := <-got; message != "POST hello" {
		t.Errorf("webhook received %q", message)
	}

	// Neither a missing nor an unreachable webhook may panic or block.
	Send("", "ignored")
	Send("http://127.0.0.1:1/secret", "unreachable")
}
