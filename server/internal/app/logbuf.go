package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/mortendnk/touchhub/server/internal/api"
)

// LogBuffer keeps the most recent log records in memory for the web UI.
type LogBuffer struct {
	mu   sync.Mutex
	buf  []api.LogEntry
	next int
	full bool
}

// NewLogBuffer returns a ring buffer of size n.
func NewLogBuffer(n int) *LogBuffer { return &LogBuffer{buf: make([]api.LogEntry, n)} }

func (b *LogBuffer) add(e api.LogEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.buf[b.next] = e
	b.next = (b.next + 1) % len(b.buf)

	if b.next == 0 {
		b.full = true
	}
}

// Recent returns up to n entries, newest first.
func (b *LogBuffer) Recent(n int) []api.LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()

	size := b.next
	if b.full {
		size = len(b.buf)
	}

	n = min(n, size)
	out := make([]api.LogEntry, 0, n)

	for i := 1; i <= n; i++ {
		out = append(out, b.buf[(b.next-i+len(b.buf))%len(b.buf)])
	}

	return out
}

// teeHandler writes to the wrapped handler and records into the buffer.
type teeHandler struct {
	next  slog.Handler
	buf   *LogBuffer
	attrs []slog.Attr
	group string
}

func (h *teeHandler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

func (h *teeHandler) Handle(ctx context.Context, r slog.Record) error {
	e := api.LogEntry{Time: r.Time.UTC(), Level: r.Level.String(), Message: r.Message}

	add := func(a slog.Attr) bool {
		if e.Attrs == nil {
			e.Attrs = map[string]string{}
		}

		key := a.Key
		if h.group != "" {
			key = h.group + "." + key
		}

		e.Attrs[key] = a.Value.String()

		return true
	}

	for _, a := range h.attrs {
		add(a)
	}

	r.Attrs(add)
	h.buf.add(e)

	return h.next.Handle(ctx, r)
}

func (h *teeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &teeHandler{next: h.next.WithAttrs(attrs), buf: h.buf, attrs: append(append([]slog.Attr(nil), h.attrs...), attrs...), group: h.group}
}

func (h *teeHandler) WithGroup(name string) slog.Handler {
	g := name
	if h.group != "" {
		g = h.group + "." + name
	}

	return &teeHandler{next: h.next.WithGroup(name), buf: h.buf, attrs: h.attrs, group: g}
}
