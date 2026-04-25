package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

const (
	// defaultPassword 是压测用户统一使用的默认密码。
	defaultPassword = "secret123"
)

// loadConfig 汇总本地压测程序需要的全部参数。
type loadConfig struct {
	WSURL          string
	Mode           string
	Clients        int
	RoomSize       int
	Workers        int
	Hold           time.Duration
	RequestTimeout time.Duration
	UsernamePrefix string
	Password       string
}

// scenarioResult 表示单个压测用户或单个压测房间组的执行结果。
type scenarioResult struct {
	Duration     time.Duration
	Players      int
	Connections  []*wsProtoClient
	RequestCount int
	Err          error
}

// summary 用于汇总整轮压测的整体结果。
type summary struct {
	StartedAt     time.Time
	FinishedAt    time.Time
	Mode          string
	Clients       int
	Groups        int
	Successes     int
	Failures      int
	Requests      int
	Durations     []time.Duration
	HeldConnCount int
	ErrorSamples  []string
}

// wsProtoClient 是压测程序内部使用的简化 WebSocket protobuf 客户端。
type wsProtoClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	pending []*pb.ServerEnvelope
}

var requestSeq atomic.Uint64

// main 负责解析命令行参数、执行压测并打印汇总结果。
func main() {
	cfg := parseFlags()
	if err := validateConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "配置错误: %v\n", err)
		os.Exit(2)
	}

	startedAt := time.Now()
	var (
		results []scenarioResult
		err     error
	)
	switch cfg.Mode {
	case "auth":
		results, err = runAuthMode(cfg)
	case "match":
		results, err = runMatchMode(cfg)
	default:
		err = fmt.Errorf("unsupported mode: %s", cfg.Mode)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "压测执行失败: %v\n", err)
		os.Exit(1)
	}

	s := buildSummary(cfg, startedAt, time.Now(), results)
	printSummary(s)
	if s.Failures != 0 {
		os.Exit(1)
	}
}

// parseFlags 解析压测程序支持的命令行参数。
func parseFlags() loadConfig {
	cfg := loadConfig{}
	flag.StringVar(&cfg.WSURL, "ws-url", "ws://127.0.0.1:8080/ws", "压测目标 WebSocket 地址")
	flag.StringVar(&cfg.Mode, "mode", "match", "压测模式：auth 或 match")
	flag.IntVar(&cfg.Clients, "clients", 200, "总客户端数量")
	flag.IntVar(&cfg.RoomSize, "room-size", 4, "match 模式下每个房间的人数")
	flag.IntVar(&cfg.Workers, "workers", 16, "并发 worker 数量")
	flag.DurationVar(&cfg.Hold, "hold", 20*time.Second, "压测完成后保持连接存活的时间")
	flag.DurationVar(&cfg.RequestTimeout, "request-timeout", 8*time.Second, "单次请求与事件等待超时")
	flag.StringVar(&cfg.UsernamePrefix, "username-prefix", fmt.Sprintf("loadtest-%d", time.Now().Unix()), "压测账号名前缀")
	flag.StringVar(&cfg.Password, "password", defaultPassword, "压测账号统一密码")
	flag.Parse()
	return cfg
}

// validateConfig 对压测参数做最小合法性校验。
func validateConfig(cfg loadConfig) error {
	if cfg.Clients <= 0 {
		return fmt.Errorf("clients must be > 0")
	}
	if cfg.Workers <= 0 {
		return fmt.Errorf("workers must be > 0")
	}
	if cfg.RequestTimeout <= 0 {
		return fmt.Errorf("request-timeout must be > 0")
	}
	if cfg.Hold < 0 {
		return fmt.Errorf("hold must be >= 0")
	}
	if strings.TrimSpace(cfg.UsernamePrefix) == "" {
		return fmt.Errorf("username-prefix must not be empty")
	}
	if cfg.Mode == "match" {
		if cfg.RoomSize < 2 || cfg.RoomSize > 4 {
			return fmt.Errorf("room-size must be between 2 and 4 in match mode")
		}
		if cfg.Clients%cfg.RoomSize != 0 {
			return fmt.Errorf("clients must be divisible by room-size in match mode")
		}
	}
	if _, err := url.ParseRequestURI(cfg.WSURL); err != nil {
		return fmt.Errorf("invalid ws-url: %w", err)
	}
	return nil
}

// runAuthMode 压登录态和长连接保持，不进入房间与对局流程。
func runAuthMode(cfg loadConfig) ([]scenarioResult, error) {
	jobs := make(chan int)
	results := make(chan scenarioResult, cfg.Clients)
	var wg sync.WaitGroup

	for worker := 0; worker < cfg.Workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results <- runAuthClient(cfg, idx)
			}
		}()
	}

	for idx := 0; idx < cfg.Clients; idx++ {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()
	close(results)

	items := collectResults(results)
	holdConnections(cfg.Hold, flattenConnections(items))
	return items, nil
}

// runAuthClient 执行单个压测账号的连接、注册、登录流程。
func runAuthClient(cfg loadConfig, idx int) scenarioResult {
	startedAt := time.Now()
	client, err := dialWS(cfg.WSURL)
	if err != nil {
		return scenarioResult{Players: 1, Err: err}
	}

	username := fmt.Sprintf("%s-u-%08d", cfg.UsernamePrefix, idx)
	requestCount, err := registerAndLogin(client, username, cfg.Password, cfg.RequestTimeout)
	if err != nil {
		_ = client.Close()
		return scenarioResult{Players: 1, RequestCount: requestCount, Err: err}
	}

	return scenarioResult{
		Duration:     time.Since(startedAt),
		Players:      1,
		Connections:  []*wsProtoClient{client},
		RequestCount: requestCount,
	}
}

// runMatchMode 压两到四人一组的最小组房与对局闭环。
func runMatchMode(cfg loadConfig) ([]scenarioResult, error) {
	groupCount := cfg.Clients / cfg.RoomSize
	jobs := make(chan int)
	results := make(chan scenarioResult, groupCount)
	var wg sync.WaitGroup

	for worker := 0; worker < cfg.Workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for groupIdx := range jobs {
				results <- runMatchGroup(cfg, groupIdx)
			}
		}()
	}

	for groupIdx := 0; groupIdx < groupCount; groupIdx++ {
		jobs <- groupIdx
	}
	close(jobs)
	wg.Wait()
	close(results)

	items := collectResults(results)
	holdConnections(cfg.Hold, flattenConnections(items))
	return items, nil
}

// runMatchGroup 执行一组玩家的建房、入房、准备、出牌、胡牌与结算闭环。
func runMatchGroup(cfg loadConfig, groupIdx int) scenarioResult {
	startedAt := time.Now()
	clients := make([]*wsProtoClient, 0, cfg.RoomSize)
	requestCount := 0
	defer func() {
		if len(clients) == 0 {
			return
		}
	}()

	baseUser := groupIdx * cfg.RoomSize
	for i := 0; i < cfg.RoomSize; i++ {
		client, err := dialWS(cfg.WSURL)
		if err != nil {
			closeClients(clients)
			return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
		}
		clients = append(clients, client)
		username := fmt.Sprintf("%s-g-%06d-p-%02d", cfg.UsernamePrefix, groupIdx, i)
		n, err := registerAndLogin(client, username, cfg.Password, cfg.RequestTimeout)
		requestCount += n
		if err != nil {
			closeClients(clients)
			return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d user %d auth: %w", groupIdx, baseUser+i, err)}
		}
	}

	roomID, n, err := createRoom(clients[0], cfg.RoomSize, cfg.RequestTimeout, groupIdx)
	requestCount += n
	if err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
	}

	for i := 1; i < cfg.RoomSize; i++ {
		n, err := joinRoom(clients[i], roomID, cfg.RequestTimeout, groupIdx, i)
		requestCount += n
		if err != nil {
			closeClients(clients)
			return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
		}
	}

	for i := 0; i < cfg.RoomSize; i++ {
		n, err := ready(clients[i], roomID, cfg.RequestTimeout, groupIdx, i)
		requestCount += n
		if err != nil {
			closeClients(clients)
			return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
		}
	}

	started, err := waitForMatchStarted(clients[0], cfg.RequestTimeout)
	if err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d wait match started: %w", groupIdx, err)}
	}

	for i := 1; i < cfg.RoomSize; i++ {
		if _, err := waitForMatchStarted(clients[i], cfg.RequestTimeout); err != nil {
			closeClients(clients)
			return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d follower wait match started: %w", groupIdx, err)}
		}
	}

	actions := started.GetMatchStartedEvent().GetMatchSnapshot().GetAvailableActions()
	if len(actions) == 0 || len(actions[0].GetTiles()) == 0 {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d missing discard action", groupIdx)}
	}
	discardAction := actions[0]
	n, err = discard(clients[0], roomID, discardAction, cfg.RequestTimeout, groupIdx)
	requestCount += n
	if err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
	}

	if _, err := waitForTileDiscarded(clients[0], cfg.RequestTimeout); err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d wait tile discarded: %w", groupIdx, err)}
	}

	window, err := waitForActionWindow(clients[1], cfg.RequestTimeout)
	if err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d wait action window: %w", groupIdx, err)}
	}
	huOption := findActionOption(window.GetActionWindowEvent().GetOptions(), pb.ActionType_ACTION_TYPE_HU)
	if huOption == nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d missing HU option", groupIdx)}
	}

	n, err = claimHu(clients[1], roomID, huOption, cfg.RequestTimeout, groupIdx)
	requestCount += n
	if err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: err}
	}

	if _, err := waitForSettlement(clients[0], cfg.RequestTimeout); err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d wait settlement: %w", groupIdx, err)}
	}
	if _, err := waitForRoomDissolved(clients[0], cfg.RequestTimeout); err != nil {
		closeClients(clients)
		return scenarioResult{Players: cfg.RoomSize, RequestCount: requestCount, Err: fmt.Errorf("group %d wait room dissolved: %w", groupIdx, err)}
	}

	return scenarioResult{
		Duration:     time.Since(startedAt),
		Players:      cfg.RoomSize,
		Connections:  clients,
		RequestCount: requestCount,
	}
}

// dialWS 建立一条 protobuf WebSocket 测试连接。
func dialWS(wsURL string) (*wsProtoClient, error) {
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{})
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("dial websocket: %w (status=%s)", err, resp.Status)
		}
		return nil, fmt.Errorf("dial websocket: %w", err)
	}
	return &wsProtoClient{conn: conn}, nil
}

// registerAndLogin 执行注册后登录，用户名冲突时会直接尝试登录。
func registerAndLogin(client *wsProtoClient, username, password string, timeout time.Duration) (int, error) {
	requestCount := 0
	registerResp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("register"),
		Payload: &pb.ClientEnvelope_RegisterRequest{RegisterRequest: &pb.RegisterRequest{
			Username: username,
			Password: password,
		}},
	}, timeout)
	requestCount++
	if err != nil {
		return requestCount, err
	}
	if errInfo := registerResp.GetError(); errInfo != nil && errInfo.GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		return requestCount, fmt.Errorf("register failed: %s (%s)", errInfo.GetCode().String(), errInfo.GetMessage())
	}

	loginResp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("login"),
		Payload: &pb.ClientEnvelope_LoginRequest{LoginRequest: &pb.LoginRequest{
			Username: username,
			Password: password,
		}},
	}, timeout)
	requestCount++
	if err != nil {
		return requestCount, err
	}
	if errInfo := loginResp.GetError(); errInfo != nil {
		return requestCount, fmt.Errorf("login failed: %s (%s)", errInfo.GetCode().String(), errInfo.GetMessage())
	}
	if loginResp.GetLoginResponse() == nil || loginResp.GetLoginResponse().GetSessionToken() == "" {
		return requestCount, errors.New("login response missing session token")
	}
	return requestCount, nil
}

// createRoom 让房主创建一个指定人数上限的房间。
func createRoom(client *wsProtoClient, roomSize int, timeout time.Duration, groupIdx int) (int64, int, error) {
	resp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("create-room"),
		Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{
			IsPublic:   true,
			MaxPlayers: int32(roomSize),
		}},
	}, timeout)
	if err != nil {
		return 0, 1, err
	}
	if errInfo := resp.GetError(); errInfo != nil {
		return 0, 1, fmt.Errorf("group %d create room failed: %s (%s)", groupIdx, errInfo.GetCode().String(), errInfo.GetMessage())
	}
	roomID := resp.GetCreateRoomResponse().GetRoomSnapshot().GetRoom().GetRoomId()
	if roomID == 0 {
		return 0, 1, fmt.Errorf("group %d create room returned empty room_id", groupIdx)
	}
	return roomID, 1, nil
}

// joinRoom 让普通玩家加入指定房间。
func joinRoom(client *wsProtoClient, roomID int64, timeout time.Duration, groupIdx, playerIdx int) (int, error) {
	resp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("join-room"),
		Payload: &pb.ClientEnvelope_JoinRoomRequest{JoinRoomRequest: &pb.JoinRoomRequest{
			RoomId: roomID,
		}},
	}, timeout)
	if err != nil {
		return 1, err
	}
	if errInfo := resp.GetError(); errInfo != nil {
		return 1, fmt.Errorf("group %d player %d join failed: %s (%s)", groupIdx, playerIdx, errInfo.GetCode().String(), errInfo.GetMessage())
	}
	return 1, nil
}

// ready 让指定玩家在房间内进入 READY 状态。
func ready(client *wsProtoClient, roomID int64, timeout time.Duration, groupIdx, playerIdx int) (int, error) {
	resp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("ready"),
		Payload: &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{
			RoomId: roomID,
		}},
	}, timeout)
	if err != nil {
		return 1, err
	}
	if errInfo := resp.GetError(); errInfo != nil {
		return 1, fmt.Errorf("group %d player %d ready failed: %s (%s)", groupIdx, playerIdx, errInfo.GetCode().String(), errInfo.GetMessage())
	}
	return 1, nil
}

// discard 让庄家执行一次合法出牌。
func discard(client *wsProtoClient, roomID int64, option *pb.ActionOption, timeout time.Duration, groupIdx int) (int, error) {
	resp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("discard"),
		Payload: &pb.ClientEnvelope_DiscardTileRequest{DiscardTileRequest: &pb.DiscardTileRequest{
			RoomId:   roomID,
			ActionId: option.GetActionId(),
			Tile:     option.GetTiles()[0],
		}},
	}, timeout)
	if err != nil {
		return 1, err
	}
	if errInfo := resp.GetError(); errInfo != nil {
		return 1, fmt.Errorf("group %d discard failed: %s (%s)", groupIdx, errInfo.GetCode().String(), errInfo.GetMessage())
	}
	return 1, nil
}

// claimHu 让二号玩家对最新弃牌提交 HU 声明。
func claimHu(client *wsProtoClient, roomID int64, option *pb.ActionOption, timeout time.Duration, groupIdx int) (int, error) {
	resp, err := client.Request(&pb.ClientEnvelope{
		RequestId: nextRequestID("claim-hu"),
		Payload: &pb.ClientEnvelope_ClaimActionRequest{ClaimActionRequest: &pb.ClaimActionRequest{
			RoomId:     roomID,
			ActionId:   option.GetActionId(),
			ActionType: pb.ActionType_ACTION_TYPE_HU,
			Tiles:      option.GetTiles(),
		}},
	}, timeout)
	if err != nil {
		return 1, err
	}
	if errInfo := resp.GetError(); errInfo != nil {
		return 1, fmt.Errorf("group %d claim hu failed: %s (%s)", groupIdx, errInfo.GetCode().String(), errInfo.GetMessage())
	}
	return 1, nil
}

// waitForMatchStarted 等待当前连接收到 MatchStartedEvent。
func waitForMatchStarted(client *wsProtoClient, timeout time.Duration) (*pb.ServerEnvelope, error) {
	return client.WaitFor(timeout, func(env *pb.ServerEnvelope) bool {
		return env.GetMatchStartedEvent() != nil
	})
}

// waitForTileDiscarded 等待当前连接收到 TileDiscardedEvent。
func waitForTileDiscarded(client *wsProtoClient, timeout time.Duration) (*pb.ServerEnvelope, error) {
	return client.WaitFor(timeout, func(env *pb.ServerEnvelope) bool {
		return env.GetTileDiscardedEvent() != nil
	})
}

// waitForActionWindow 等待当前连接收到 ActionWindowEvent。
func waitForActionWindow(client *wsProtoClient, timeout time.Duration) (*pb.ServerEnvelope, error) {
	return client.WaitFor(timeout, func(env *pb.ServerEnvelope) bool {
		return env.GetActionWindowEvent() != nil
	})
}

// waitForSettlement 等待当前连接收到 SettlementEvent。
func waitForSettlement(client *wsProtoClient, timeout time.Duration) (*pb.ServerEnvelope, error) {
	return client.WaitFor(timeout, func(env *pb.ServerEnvelope) bool {
		return env.GetSettlementEvent() != nil
	})
}

// waitForRoomDissolved 等待当前连接收到 RoomDissolvedEvent。
func waitForRoomDissolved(client *wsProtoClient, timeout time.Duration) (*pb.ServerEnvelope, error) {
	return client.WaitFor(timeout, func(env *pb.ServerEnvelope) bool {
		return env.GetRoomDissolvedEvent() != nil
	})
}

// findActionOption 从动作窗口中找到指定类型的动作选项。
func findActionOption(options []*pb.ActionOption, actionType pb.ActionType) *pb.ActionOption {
	for _, option := range options {
		if option.GetActionType() == actionType {
			return option
		}
	}
	return nil
}

// Request 发送一条请求，并等待 request_id 对应的直接响应。
func (c *wsProtoClient) Request(env *pb.ClientEnvelope, timeout time.Duration) (*pb.ServerEnvelope, error) {
	if err := c.Send(env, timeout); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := c.readRaw(time.Until(deadline))
		if err != nil {
			return nil, err
		}
		if response.GetRequestId() == env.GetRequestId() {
			return response, nil
		}
		c.pending = append(c.pending, response)
	}
	return nil, fmt.Errorf("request timeout waiting for response %s", env.GetRequestId())
}

// WaitFor 等待当前连接收到满足条件的主动事件。
func (c *wsProtoClient) WaitFor(timeout time.Duration, predicate func(env *pb.ServerEnvelope) bool) (*pb.ServerEnvelope, error) {
	for i := range c.pending {
		if predicate(c.pending[i]) {
			env := c.pending[i]
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			return env, nil
		}
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env, err := c.readRaw(time.Until(deadline))
		if err != nil {
			return nil, err
		}
		if predicate(env) {
			return env, nil
		}
		c.pending = append(c.pending, env)
	}
	return nil, errors.New("wait for event timeout")
}

// Send 把客户端封包编码后写入服务端。
func (c *wsProtoClient) Send(env *pb.ClientEnvelope, timeout time.Duration) error {
	payload, err := proto.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}
	if err := c.conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		return fmt.Errorf("write websocket message: %w", err)
	}
	return nil
}

// StartKeepalive 在保持连接阶段周期性发送 ping，避免服务端读超时关闭连接。
func (c *wsProtoClient) StartKeepalive(interval time.Duration) func() {
	if interval <= 0 {
		return func() {}
	}
	stopCh := make(chan struct{})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				c.writeMu.Lock()
				_ = c.conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(3*time.Second))
				c.writeMu.Unlock()
			}
		}
	}()
	return func() {
		close(stopCh)
	}
}

// Close 主动关闭底层 WebSocket 连接。
func (c *wsProtoClient) Close() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.Close()
}

// readRaw 直接从底层连接读取一条服务端封包。
func (c *wsProtoClient) readRaw(timeout time.Duration) (*pb.ServerEnvelope, error) {
	if timeout <= 0 {
		timeout = time.Millisecond
	}
	if err := c.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, fmt.Errorf("set read deadline: %w", err)
	}
	messageType, payload, err := c.conn.ReadMessage()
	if err != nil {
		return nil, fmt.Errorf("read websocket message: %w", err)
	}
	if messageType != websocket.BinaryMessage {
		return nil, fmt.Errorf("unexpected websocket message type: %d", messageType)
	}
	var env pb.ServerEnvelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		return nil, fmt.Errorf("unmarshal server envelope: %w", err)
	}
	return &env, nil
}

// collectResults 把结果通道收集为切片，便于后续统一汇总。
func collectResults(results <-chan scenarioResult) []scenarioResult {
	items := make([]scenarioResult, 0)
	for result := range results {
		items = append(items, result)
	}
	return items
}

// flattenConnections 从所有结果里提取成功场景留下的连接。
func flattenConnections(results []scenarioResult) []*wsProtoClient {
	conns := make([]*wsProtoClient, 0)
	for _, result := range results {
		conns = append(conns, result.Connections...)
	}
	return conns
}

// holdConnections 在压测主流程结束后把全部连接额外保持一段时间。
func holdConnections(hold time.Duration, connections []*wsProtoClient) {
	if len(connections) == 0 {
		return
	}
	stops := make([]func(), 0, len(connections))
	for _, conn := range connections {
		stops = append(stops, conn.StartKeepalive(20*time.Second))
	}
	if hold > 0 {
		time.Sleep(hold)
	}
	for _, stop := range stops {
		stop()
	}
	closeClients(connections)
}

// closeClients 关闭一组 WebSocket 客户端连接。
func closeClients(clients []*wsProtoClient) {
	for _, client := range clients {
		if client == nil {
			continue
		}
		_ = client.Close()
	}
}

// buildSummary 根据全部场景结果构造最终汇总信息。
func buildSummary(cfg loadConfig, startedAt, finishedAt time.Time, results []scenarioResult) summary {
	s := summary{
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		Mode:       cfg.Mode,
		Clients:    cfg.Clients,
	}
	if cfg.Mode == "match" {
		s.Groups = cfg.Clients / cfg.RoomSize
	}

	for _, result := range results {
		s.Requests += result.RequestCount
		s.HeldConnCount += len(result.Connections)
		if result.Err != nil {
			s.Failures++
			if len(s.ErrorSamples) < 5 {
				s.ErrorSamples = append(s.ErrorSamples, result.Err.Error())
			}
			continue
		}
		s.Successes++
		s.Durations = append(s.Durations, result.Duration)
	}
	return s
}

// printSummary 把压测汇总结果打印到标准输出。
func printSummary(s summary) {
	wall := s.FinishedAt.Sub(s.StartedAt)
	fmt.Printf("mode=%s\n", s.Mode)
	fmt.Printf("clients=%d\n", s.Clients)
	if s.Groups != 0 {
		fmt.Printf("groups=%d\n", s.Groups)
	}
	fmt.Printf("successes=%d failures=%d held_connections=%d\n", s.Successes, s.Failures, s.HeldConnCount)
	fmt.Printf("requests=%d wall_time=%s\n", s.Requests, wall)
	if wall > 0 {
		fmt.Printf("throughput_players_per_sec=%.2f\n", float64(s.Clients)/wall.Seconds())
		if s.Groups != 0 {
			fmt.Printf("throughput_groups_per_sec=%.2f\n", float64(s.Groups)/wall.Seconds())
		}
	}
	if len(s.Durations) == 0 {
		for _, sample := range s.ErrorSamples {
			fmt.Printf("error_sample=%s\n", sample)
		}
		return
	}
	sort.Slice(s.Durations, func(i, j int) bool { return s.Durations[i] < s.Durations[j] })
	fmt.Printf("latency_min=%s\n", s.Durations[0])
	fmt.Printf("latency_p50=%s\n", percentile(s.Durations, 0.50))
	fmt.Printf("latency_p95=%s\n", percentile(s.Durations, 0.95))
	fmt.Printf("latency_p99=%s\n", percentile(s.Durations, 0.99))
	fmt.Printf("latency_max=%s\n", s.Durations[len(s.Durations)-1])
	for _, sample := range s.ErrorSamples {
		fmt.Printf("error_sample=%s\n", sample)
	}
}

// percentile 计算一组耗时的分位值。
func percentile(items []time.Duration, ratio float64) time.Duration {
	if len(items) == 0 {
		return 0
	}
	if ratio <= 0 {
		return items[0]
	}
	if ratio >= 1 {
		return items[len(items)-1]
	}
	index := int(float64(len(items)-1) * ratio)
	return items[index]
}

// nextRequestID 为压测请求生成简单稳定的唯一请求 ID。
func nextRequestID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, requestSeq.Add(1))
}
