package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

const maxFrame = 64 << 20

// A local control response can arrive while a multi-chunk assistant message
// is streaming. Only complete JSON lines may compete for the SDK pipe.
type frameWriter struct {
	mu  sync.Mutex
	dst io.Writer
}

func (w *frameWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dst = nil
}
func (w *frameWriter) send(line []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dst == nil {
		return io.ErrClosedPipe
	}
	b := append(line, '\n')
	if n, err := w.dst.Write(b); err != nil {
		return err
	} else if n != len(b) {
		return io.ErrShortWrite
	}
	return nil
}
func (w *frameWriter) reply(id string, reason string) error {
	line, err := json.Marshal(map[string]any{"type": "control_response", "response": map[string]string{"subtype": "error", "request_id": id, "error": reason}})
	if err != nil {
		return err
	}
	return w.send(line)
}

// os/exec serializes Write calls here and drains them before Wait returns.
// Never return half a frame to the SDK on a cancelled or truncated stream.
type frameOutput struct {
	tail []byte
	emit func([]byte) error
}

func (s *frameOutput) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		end := i
		if end < 0 {
			end = len(data)
		}
		if len(s.tail)+end > maxFrame {
			return n - len(data), errFrame
		}
		if i < 0 {
			s.tail = append(s.tail, data...)
			break
		}
		line := data[:i]
		if len(s.tail) > 0 {
			line = append(s.tail, line...)
			s.tail = nil
		}
		if len(line) > 0 {
			if err := s.emit(line); err != nil {
				return n - len(data), err
			}
		}
		data = data[i+1:]
	}
	return n, nil
}

func newMessageID() string {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return ""
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}
