package websocket

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/coder/websocket"

	"github.com/taigrr/socketio/engineio/message"
	"github.com/taigrr/socketio/engineio/parser"
	"github.com/taigrr/socketio/engineio/transport"
)

// noReadLimit disables coder/websocket's default 32KiB read limit, matching
// the unlimited message size previously allowed by gorilla/websocket.
const noReadLimit = -1

type Server struct {
	callback transport.Callback
	conn     *websocket.Conn
	reader   *messageReader
	ctx      context.Context
	cancel   context.CancelFunc
}

// AcceptOptions are the coder/websocket options used to promote incoming HTTP
// requests to WebSocket connections. They are exported so applications can
// tune subprotocols, compression, and—most importantly—the origin policy.
//
// By default OriginPatterns is empty and InsecureSkipVerify is false, which
// makes coder/websocket enforce a same-origin policy (the request Origin host
// must match the Host header). This is the safe default and prevents
// Cross-Site WebSocket Hijacking. To allow specific cross-origin hosts, set
// OriginPatterns; to accept any origin, set InsecureSkipVerify, e.g.:
//
//	websocket.AcceptOptions.OriginPatterns = []string{"example.com"}
//	websocket.AcceptOptions.InsecureSkipVerify = true
var AcceptOptions = &websocket.AcceptOptions{}

func NewServer(w http.ResponseWriter, r *http.Request, callback transport.Callback) (transport.Server, error) {
	conn, err := websocket.Accept(w, r, AcceptOptions)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(noReadLimit)

	// The connection outlives the upgrade handler, so detach from the
	// request's cancellation while keeping its values.
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))

	ret := &Server{
		callback: callback,
		conn:     conn,
		reader:   &messageReader{conn: conn},
		ctx:      ctx,
		cancel:   cancel,
	}

	go ret.serve()

	return ret, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusBadRequest)
}

func (s *Server) NextWriter(msgType message.MessageType, packetType parser.PacketType) (io.WriteCloser, error) {
	return nextWriter(s.ctx, s.conn, msgType, packetType)
}

func (s *Server) Close() error {
	err := closeConn(s.conn)
	s.cancel()
	return err
}

func (s *Server) serve() {
	defer s.callback.OnClose(s)
	defer s.cancel()

	for {
		decoder, err := s.reader.nextDecoder(s.ctx)
		if err != nil {
			s.conn.CloseNow()
			return
		}
		s.callback.OnPacket(decoder)
		decoder.Close()
	}
}

func nextWriter(ctx context.Context, conn *websocket.Conn, msgType message.MessageType, packetType parser.PacketType) (io.WriteCloser, error) {
	wsType, newEncoder := websocket.MessageText, parser.NewStringEncoder
	if msgType == message.MessageBinary {
		wsType, newEncoder = websocket.MessageBinary, parser.NewBinaryEncoder
	}

	writer, err := conn.Writer(ctx, wsType)
	if err != nil {
		return nil, err
	}
	return newEncoder(writer, packetType)
}

// messageReader hands out successive message readers, discarding any unread
// remainder of the previous message first, as gorilla/websocket's NextReader
// did. coder/websocket otherwise fails with "previous message not read to
// completion".
type messageReader struct {
	conn *websocket.Conn
	prev io.Reader
}

func (m *messageReader) nextDecoder(ctx context.Context) (*parser.PacketDecoder, error) {
	if m.prev != nil {
		if _, err := io.Copy(io.Discard, m.prev); err != nil {
			return nil, err
		}
		m.prev = nil
	}
	_, reader, err := m.conn.Reader(ctx)
	if err != nil {
		return nil, err
	}
	m.prev = reader
	return parser.NewDecoder(reader)
}

// closeConn performs the close handshake. If the peer does not answer in
// time the connection is still torn down, so that is not reported as an
// error, matching gorilla/websocket's Close which never waited on the peer.
func closeConn(conn *websocket.Conn) error {
	err := conn.Close(websocket.StatusNormalClosure, "")
	if errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	return err
}
