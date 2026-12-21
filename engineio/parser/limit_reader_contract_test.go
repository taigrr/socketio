package parser

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestLimitReaderPreservesNextPacket(t *testing.T) {
	for _, limit := range []int{0, 1, 5, 10241} {
		for _, prefix := range []int{0, 1, 3} {
			t.Run(fmt.Sprintf("limit=%d/prefix=%d", limit, prefix), func(t *testing.T) {
				packet := strings.Repeat("x", limit)
				const nextPacket = "next-packet"
				source := bytes.NewBufferString(packet + nextPacket)
				reader := newLimitReader(source, limit)
				buffer := make([]byte, prefix)
				if prefix > 0 {
					count, err := reader.Read(buffer)
					want := min(prefix, limit)
					if count != want || string(buffer[:count]) != packet[:want] {
						t.Fatalf("Read = %q (%d bytes), want %q", buffer[:count], count, packet[:want])
					}
					if limit == 0 && err != io.EOF || limit > 0 && err != nil {
						t.Fatalf("Read error = %v", err)
					}
				}
				for attempt := 0; attempt < 2; attempt++ {
					if err := reader.Close(); err != nil {
						t.Fatalf("Close: %v", err)
					}
					if source.String() != nextPacket {
						t.Fatalf("remaining stream = %q, want %q", source.String(), nextPacket)
					}
					if count, err := reader.Read(make([]byte, 20)); count != 0 || err != io.EOF {
						t.Fatalf("Read after Close = (%d, %v), want (0, EOF)", count, err)
					}
				}
			})
		}
	}
}

type dataErrorReader struct {
	calls int
	err   error
}

func (reader *dataErrorReader) Read(buffer []byte) (int, error) {
	reader.calls++
	return copy(buffer, "abc"), reader.err
}

func TestLimitReaderDataWithError(t *testing.T) {
	failure := errors.New("source failed")
	for _, sourceError := range []error{io.EOF, failure} {
		t.Run(sourceError.Error(), func(t *testing.T) {
			source := &dataErrorReader{err: sourceError}
			reader := newLimitReader(source, 3)
			buffer := make([]byte, 10)
			count, err := reader.Read(buffer)
			if count != 3 || string(buffer[:count]) != "abc" || err != sourceError {
				t.Fatalf("Read = (%q, %v), want (abc, %v)", buffer[:count], err, sourceError)
			}
			if err := reader.Close(); err != nil {
				t.Fatalf("Close exhausted reader: %v", err)
			}
			if count, err := reader.Read(buffer); count != 0 || err != io.EOF {
				t.Fatalf("Read exhausted reader = (%d, %v)", count, err)
			}
			if source.calls != 1 {
				t.Fatalf("source called %d times, want 1", source.calls)
			}
		})
	}
}

func TestLimitReaderClosePropagatesSourceError(t *testing.T) {
	failure := errors.New("source failed while draining")
	source := &dataErrorReader{err: failure}
	reader := newLimitReader(source, 5)
	if err := reader.Close(); err != failure {
		t.Fatalf("Close = %v, want original error %v", err, failure)
	}
	if reader.remain != 2 || source.calls != 1 {
		t.Fatalf("drain state = (%d remaining, %d calls), want (2, 1)", reader.remain, source.calls)
	}
}
