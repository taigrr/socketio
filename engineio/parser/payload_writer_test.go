package parser

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type payloadWriterFunc func([]byte) (int, error)

func (write payloadWriterFunc) Write(data []byte) (int, error) {
	return write(data)
}

func TestPayloadEncodeToWriterProgress(t *testing.T) {
	writeErr := errors.New("write failed")
	for _, binary := range []bool{false, true} {
		name := "string"
		if binary {
			name = "binary"
		}
		t.Run(name, func(t *testing.T) {
			for _, test := range []struct {
				name     string
				stall    bool
				progress int
				writeErr error
				wantErr  error
			}{
				{name: "short writes", progress: 2},
				{name: "no progress", stall: true, wantErr: io.ErrShortWrite},
				{name: "stalls after progress", stall: true, progress: 2, wantErr: io.ErrShortWrite},
				{name: "error without progress", writeErr: writeErr, wantErr: writeErr},
				{name: "error with progress", progress: 2, writeErr: writeErr, wantErr: writeErr},
			} {
				t.Run(test.name, func(t *testing.T) {
					encoder := NewStringPayloadEncoder()
					want := []byte("4:4abc1:2")
					if binary {
						encoder = NewBinaryPayloadEncoder()
						want = []byte{0, 4, 255, '4', 'a', 'b', 'c', 0, 1, 255, '2'}
					}
					for _, packet := range []struct {
						kind PacketType
						data string
					}{{MESSAGE, "abc"}, {PING, ""}} {
						writer, err := encoder.NextString(packet.kind)
						if err != nil {
							t.Fatal(err)
						}
						if _, err := io.WriteString(writer, packet.data); err != nil {
							t.Fatal(err)
						}
						if err := writer.Close(); err != nil {
							t.Fatal(err)
						}
					}
					var output bytes.Buffer
					calls := 0
					writer := payloadWriterFunc(func(data []byte) (int, error) {
						calls++
						// Bound the regression even if EncodeTo retries zero-progress writes.
						if calls > len(want)+1 {
							t.Fatal("EncodeTo failed to stop after a stalled write")
						}
						count := min(test.progress, len(data))
						if test.stall && calls > 1 {
							count = 0
						}
						output.Write(data[:count])
						return count, test.writeErr
					})
					if err := encoder.EncodeTo(writer); !errors.Is(err, test.wantErr) {
						t.Fatalf("EncodeTo error = %v, want %v", err, test.wantErr)
					}
					if test.wantErr == nil {
						if !bytes.Equal(output.Bytes(), want) {
							t.Fatalf("encoded payload = %v, want %v", output.Bytes(), want)
						}
					} else {
						wantCalls := 1
						if test.stall && test.progress > 0 {
							wantCalls = 2
						}
						if calls != wantCalls {
							t.Fatalf("Write calls = %d, want %d", calls, wantCalls)
						}
					}
					if err := encoder.EncodeTo(io.Discard); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}
