package channel

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

var errStreamHeaderDeadline = errors.New("upstream response-header deadline exceeded")

type streamHeaderDeadline struct {
	ctx        context.Context
	cancel     context.CancelCauseFunc
	timer      *time.Timer
	clientCtx  context.Context
	stopClient func() bool
	deadlineAt time.Time
}

// A timer can be stopped after headers; a context.WithTimeout deadline cannot.
func newStreamHeaderDeadline(parent, clientCtx context.Context, timeout time.Duration) *streamHeaderDeadline {
	ctx, cancel := context.WithCancelCause(parent)
	guard := &streamHeaderDeadline{ctx: ctx, cancel: cancel, clientCtx: clientCtx, deadlineAt: time.Now().Add(timeout)}
	guard.timer = time.AfterFunc(timeout, func() { cancel(errStreamHeaderDeadline) })
	guard.stopClient = context.AfterFunc(clientCtx, func() { cancel(clientCtx.Err()) })
	if clientCtx.Err() != nil {
		cancel(clientCtx.Err())
	}
	return guard
}

func (g *streamHeaderDeadline) receivedHeaders(status int) error {
	if !time.Now().Before(g.deadlineAt) {
		g.cancel(errStreamHeaderDeadline)
	}
	if status != http.StatusOK {
		// Error-body reads do not enter the stream scanner, so keep their deadline.
		return g.ctx.Err()
	}
	if !g.timer.Stop() {
		g.cancel(errStreamHeaderDeadline)
	}
	if !g.stopClient() && g.clientCtx.Err() != nil {
		g.cancel(g.clientCtx.Err())
	}
	return g.ctx.Err()
}

func (g *streamHeaderDeadline) close() {
	g.timer.Stop()
	g.stopClient()
	g.cancel(nil)
}

type upstreamRequestTiming struct {
	started time.Time
	phase   atomic.Value
}

func traceUpstreamRequest(req *http.Request) (*http.Request, *upstreamRequestTiming) {
	timing := &upstreamRequestTiming{started: time.Now()}
	timing.phase.Store("waiting_connection")
	trace := &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { timing.phase.Store("dns") },
		ConnectStart:      func(string, string) { timing.phase.Store("tcp_connect") },
		TLSHandshakeStart: func() { timing.phase.Store("tls_handshake") },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err == nil {
				timing.phase.Store("waiting_connection")
			}
		},
		GotConn:      func(httptrace.GotConnInfo) { timing.phase.Store("sending_request") },
		WroteHeaders: func() { timing.phase.Store("sending_request_body") },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				timing.phase.Store("waiting_response_headers")
			}
		},
		GotFirstResponseByte: func() { timing.phase.Store("reading_response_headers") },
	}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), timing
}
