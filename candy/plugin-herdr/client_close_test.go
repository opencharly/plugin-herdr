package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
)

// closeErrConn makes Close return err (after closing the underlying conn), so a test reaches
// the close-error branch of call().
type closeErrConn struct {
	net.Conn
	err error
}

func (c closeErrConn) Close() error {
	_ = c.Conn.Close()
	return c.err
}

// serveOne answers exactly one NDJSON request on conn, echoing the request id.
func serveOne(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		return
	}
	_, _ = fmt.Fprintf(conn, `{"id":%q,"result":{"type":"pane_current"}}`+"\n", req.ID)
}

func withDial(t *testing.T, f func(ctx context.Context, network, addr string) (net.Conn, error)) {
	t.Helper()
	orig := dialContext
	dialContext = f
	t.Cleanup(func() { dialContext = orig })
}

// TestCallReturnsCloseError pins the close-error branch: when the exchange succeeds but the
// connection's Close fails, call returns that error. It fails when the defer discards the close
// error (the `_ = conn.Close()` alternative).
func TestCallReturnsCloseError(t *testing.T) {
	client, server := net.Pipe()
	go serveOne(server)
	wantErr := errors.New("close failed")
	withDial(t, func(context.Context, string, string) (net.Conn, error) {
		return closeErrConn{Conn: client, err: wantErr}, nil
	})
	c := newNDJSONClient("tcp:test")
	if _, _, err := c.call(context.Background(), "pane.current", struct{}{}); err == nil || !strings.Contains(err.Error(), wantErr.Error()) {
		t.Fatalf("call error = %v, want the close error %q", err, wantErr)
	}
}

// TestCallReturnsResultWhenCloseSucceeds pins the happy path: a clean close leaves the result and
// a nil error untouched.
func TestCallReturnsResultWhenCloseSucceeds(t *testing.T) {
	client, server := net.Pipe()
	go serveOne(server)
	withDial(t, func(context.Context, string, string) (net.Conn, error) {
		return client, nil
	})
	c := newNDJSONClient("tcp:test")
	raw, arm, err := c.call(context.Background(), "pane.current", struct{}{})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if arm != "pane_current" || len(raw) == 0 {
		t.Fatalf("call = (%s, %s), want the pane_current result", raw, arm)
	}
}
