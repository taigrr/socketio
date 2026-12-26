package websocket

import (
	"context"
	"io"
	"net/http"

	"github.com/coder/websocket"

	"github.com/taigrr/socketio/engineio/message"
	"github.com/taigrr/socketio/engineio/parser"
	"github.com/taigrr/socketio/engineio/transport"
)

type client struct {
	conn   *websocket.Conn
	reader *messageReader
	resp   *http.Response
	ctx    context.Context
}

func NewClient(r *http.Request) (transport.Client, error) {
	ctx := r.Context()
	conn, resp, err := websocket.Dial(ctx, r.URL.String(), &websocket.DialOptions{
		HTTPHeader: r.Header,
	})
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(noReadLimit)

	return &client{
		conn:   conn,
		reader: &messageReader{conn: conn},
		resp:   resp,
		ctx:    ctx,
	}, nil
}

func (c *client) Response() *http.Response {
	return c.resp
}

func (c *client) NextReader() (*parser.PacketDecoder, error) {
	return c.reader.nextDecoder(c.ctx)
}

func (c *client) NextWriter(msgType message.MessageType, packetType parser.PacketType) (io.WriteCloser, error) {
	return nextWriter(c.ctx, c.conn, msgType, packetType)
}

func (c *client) Close() error {
	return closeConn(c.conn)
}
