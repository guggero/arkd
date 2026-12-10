package explorer

import (
	"context"
	"fmt"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestIsCloseError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "websocket normal closure",
			err:      &websocket.CloseError{Code: websocket.CloseNormalClosure},
			expected: true,
		},
		{
			name:     "websocket going away",
			err:      &websocket.CloseError{Code: websocket.CloseGoingAway},
			expected: true,
		},
		{
			// CloseAbnormalClosure = TCP dropped without WS close frame.
			// Must trigger reconnect, not a permanent clean close.
			name:     "websocket abnormal closure is not a close error",
			err:      &websocket.CloseError{Code: websocket.CloseAbnormalClosure},
			expected: false,
		},
		{
			name:     "net.ErrClosed",
			err:      net.ErrClosed,
			expected: true,
		},
		{
			name:     "net.ErrClosed wrapped in net.OpError",
			err:      &net.OpError{Op: "read", Err: net.ErrClosed},
			expected: true,
		},
		{
			name:     "context canceled",
			err:      context.Canceled,
			expected: true,
		},
		{
			// Exact shape produced by gorilla/websocket WriteControl on a dead TCP connection:
			// write tcp <local>-><remote>: write: broken pipe
			name: "broken pipe wrapped in net.OpError",
			err: &net.OpError{
				Op:  "write",
				Err: &os.SyscallError{Syscall: "write", Err: syscall.EPIPE},
			},
			expected: true,
		},
		{
			name:     "plain broken pipe syscall error",
			err:      fmt.Errorf("write failed: %w", syscall.EPIPE),
			expected: true,
		},
		{
			name:     "timeout error is not a close error",
			err:      os.ErrDeadlineExceeded,
			expected: false,
		},
		{
			name:     "connection reset is not a close error",
			err:      &net.OpError{Op: "read", Err: &os.SyscallError{Syscall: "read", Err: syscall.ECONNRESET}},
			expected: false,
		},
		{
			name:     "generic error is not a close error",
			err:      fmt.Errorf("some random error"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, isCloseError(tt.err))
		})
	}
}

// timeoutError is a helper that implements the Timeout() bool interface.
type timeoutError struct{}

func (e *timeoutError) Error() string   { return "timeout" }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return true }
