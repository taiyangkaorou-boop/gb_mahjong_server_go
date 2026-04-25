package ws

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"google.golang.org/protobuf/proto"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// Conn 封装单条 WebSocket 连接的传输状态与鉴权上下文。
type Conn struct {
	ws           *websocket.Conn
	mu           sync.RWMutex
	writeMu      sync.Mutex
	afterMu      sync.Mutex
	afterWrite   []func()
	principal    *auth.SessionPrincipal
	sessionToken string
	clientIP     string
	userAgent    string
	seq          atomic.Uint64
}

// NewConn 为底层 gorilla 连接创建上层包装对象。
func NewConn(ws *websocket.Conn, clientIP, userAgent string) *Conn {
	return &Conn{ws: ws, clientIP: clientIP, userAgent: userAgent}
}

// SetPrincipal 把鉴权后的主体信息绑定到当前连接。
func (c *Conn) SetPrincipal(principal auth.SessionPrincipal) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.principal = &principal
	c.sessionToken = principal.SessionToken
}

// Principal 返回当前连接绑定的主体副本，避免外部直接持有内部指针。
func (c *Conn) Principal() (*auth.SessionPrincipal, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.principal == nil {
		return nil, false
	}
	copy := *c.principal
	return &copy, true
}

// ClearPrincipal 清空连接上的鉴权上下文，用于登出后回退到未鉴权状态。
func (c *Conn) ClearPrincipal() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.principal = nil
	c.sessionToken = ""
}

// SessionToken 返回当前连接缓存的原始 session token。
func (c *Conn) SessionToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sessionToken
}

// ClientIP 返回握手阶段提取出的客户端来源地址。
func (c *Conn) ClientIP() string {
	return c.clientIP
}

// UserAgent 返回握手阶段记录的客户端 User-Agent。
func (c *Conn) UserAgent() string {
	return c.userAgent
}

// NextSeq 为当前连接生成严格递增的服务端消息序号。
func (c *Conn) NextSeq() uint64 {
	return c.seq.Add(1)
}

// AfterResponse 把一个“主响应发出后再执行”的回调追加到当前连接。
func (c *Conn) AfterResponse(fn func()) {
	if fn == nil {
		return
	}
	c.afterMu.Lock()
	defer c.afterMu.Unlock()
	c.afterWrite = append(c.afterWrite, fn)
}

// RunAfterResponse 依次执行本轮请求收集到的所有后置回调。
func (c *Conn) RunAfterResponse() {
	c.afterMu.Lock()
	callbacks := append([]func(){}, c.afterWrite...)
	c.afterWrite = nil
	c.afterMu.Unlock()

	for _, callback := range callbacks {
		callback()
	}
}

// WriteEnvelope 以线程安全方式把 protobuf 封包写回当前连接。
func (c *Conn) WriteEnvelope(env *pb.ServerEnvelope) error {
	payload, err := proto.Marshal(env)
	if err != nil {
		return err
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return c.ws.WriteMessage(websocket.BinaryMessage, payload)
}
