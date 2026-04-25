package testkit

import (
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// WSClient 封装测试里常用的 protobuf WebSocket 收发逻辑。
type WSClient struct {
	conn    *websocket.Conn
	pending []*pb.ServerEnvelope
}

// DialWS 建立一条测试用 WebSocket 连接，并在测试结束时自动关闭。
func DialWS(t testing.TB, wsURL string) *WSClient {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("建立 WebSocket 连接失败: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})
	return &WSClient{conn: conn}
}

// Send 把客户端封包编码后写入服务端。
func (c *WSClient) Send(t testing.TB, env *pb.ClientEnvelope) {
	t.Helper()
	payload, err := proto.Marshal(env)
	if err != nil {
		t.Fatalf("编码客户端封包失败: %v", err)
	}
	if err := c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("设置写超时失败: %v", err)
	}
	if err := c.conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatalf("写入 WebSocket 消息失败: %v", err)
	}
}

// Read 读取并反序列化一条服务端响应封包。
func (c *WSClient) Read(t testing.TB) *pb.ServerEnvelope {
	t.Helper()
	return c.ReadWithTimeout(t, 5*time.Second)
}

// ReadWithTimeout 允许测试按需覆盖默认读超时。
func (c *WSClient) ReadWithTimeout(t testing.TB, timeout time.Duration) *pb.ServerEnvelope {
	t.Helper()
	if len(c.pending) != 0 {
		env := c.pending[0]
		c.pending = c.pending[1:]
		return env
	}
	return c.readRaw(t, timeout)
}

// readRaw 直接从底层连接读取一条服务端封包。
func (c *WSClient) readRaw(t testing.TB, timeout time.Duration) *pb.ServerEnvelope {
	t.Helper()
	if err := c.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatalf("设置读超时失败: %v", err)
	}
	messageType, payload, err := c.conn.ReadMessage()
	if err != nil {
		t.Fatalf("读取 WebSocket 消息失败: %v", err)
	}
	if messageType != websocket.BinaryMessage {
		t.Fatalf("收到非二进制帧: %d", messageType)
	}
	var env pb.ServerEnvelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		t.Fatalf("解码服务端封包失败: %v", err)
	}
	return &env
}

// Request 是测试里最常用的“发一条、收一条”快捷方法。
func (c *WSClient) Request(t testing.TB, env *pb.ClientEnvelope) *pb.ServerEnvelope {
	t.Helper()
	c.Send(t, env)
	for {
		response := c.readRaw(t, 5*time.Second)
		if response.GetRequestId() == env.GetRequestId() {
			return response
		}
		c.pending = append(c.pending, response)
	}
}

// Close 主动关闭底层 WebSocket 连接，便于模拟断线重连场景。
func (c *WSClient) Close() error {
	return c.conn.Close()
}
