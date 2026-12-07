package src

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	defaultReconnectDelay     = 5 * time.Second
	maxReconnectDelay         = 60 * time.Second
	reconnectDelayMultiplier  = 2.0
	pingInterval              = 30 * time.Second
	websocketHandshakeTimeout = 10 * time.Second
	websocketWriteTimeout     = 10 * time.Second
	authChatsCount            = 40
)

type ClientHandler interface {
	GetFromWebSocketHandlers() []func(string)
	GetToWebSocketHandlers() []func(string)
	GetDisconnectedHandlers() []func(string)
	GetBeforeReconnectHandlers() []func(string)
	GetAfterReconnectHandlers() []func()
	ReportAuthenticationFailure(error)
	ReportAuthenticationSuccess()
	SetMe(Me)
	SetChats([]Chat)
	SetConnectionTime(time.Time)
}

type Connection struct {
	config              *Config
	client              ClientHandler
	conn                *websocket.Conn
	connected           atomic.Bool
	requestBuilder      *RequestBuilder
	messageQueue        chan WebSocketPayload
	responseFutures     map[int]chan WebSocketPayload
	pingTicker          *time.Ticker
	lastPongTime        time.Time
	lastInSeq           int
	reconnectAttempts   int
	currentDelay        time.Duration
	maxBackoffDelay     time.Duration
	manualStop          bool
	performingReconnect bool
	reconnectLock       sync.Mutex
	stopCh              chan struct{}
	stopOnce            sync.Once
	writeMu             sync.Mutex
	activeUntil         atomic.Int64
	log                 *Logger
	protocolLog         *Logger

	mu sync.RWMutex
}

func NewConnection(config *Config, client ClientHandler) *Connection {
	return &Connection{
		config:          config,
		client:          client,
		requestBuilder:  NewRequestBuilder(config),
		messageQueue:    make(chan WebSocketPayload, 1000),
		responseFutures: make(map[int]chan WebSocketPayload),
		currentDelay:    defaultReconnectDelay,
		maxBackoffDelay: maxReconnectDelay,
		log:             config.Logger("max"),
		protocolLog:     config.Logger("protocol"),
	}
}

func (c *Connection) interactive() bool {
	return !c.config.GhostMode || time.Now().UnixMilli() < c.activeUntil.Load()
}

func (c *Connection) ShowOnline(duration time.Duration) {
	wasInteractive := c.interactive()
	c.activeUntil.Store(time.Now().Add(duration).UnixMilli())
	if wasInteractive || !c.connected.Load() {
		return
	}
	if err := c.send(c.requestBuilder.Ping(true)); err != nil {
		c.log.Warnf("Failed to show the account online: %v", err)
	}
}

func (c *Connection) closeStopCh() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

func (c *Connection) handshakeHeaders() http.Header {
	ua := c.config.UserAgent
	headers := http.Header{}
	headers.Set("Origin", "https://web.max.ru")
	headers.Set("Cache-Control", "no-cache")
	if ua.AcceptLanguage != "" {
		headers.Set("Accept-Language", ua.AcceptLanguage)
	}
	headers.Set("Pragma", "no-cache")
	headers.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	headers.Set("User-Agent", ua.UserAgent)
	return headers
}

func (c *Connection) Connect() error {
	if c.connected.Load() {
		return nil
	}

	if c.config.UserAgent.UserAgent == "" {
		return ErrInvalidUserAgent
	}

	dialer := websocket.Dialer{
		HandshakeTimeout:  websocketHandshakeTimeout,
		EnableCompression: true,
	}

	maxProxy := GetMaxProxy(c.config)
	if maxProxy != nil {
		socks5Dialer, err := BuildSOCKS5Dialer(maxProxy)
		if err != nil {
			return fmt.Errorf("failed to build SOCKS5 dialer for MAX: %w", err)
		}
		c.log.Infof("Connecting to WebSocket via SOCKS5 proxy %s:%d", maxProxy.Host, maxProxy.Port)
		dialer.NetDial = socks5Dialer.Dial
	}

	conn, _, err := dialer.Dial(WEBSOCKET_URL, c.handshakeHeaders())
	if err != nil {
		return NewConnectionError("failed to connect: " + err.Error())
	}

	c.conn = conn
	c.connected.Store(true)
	c.lastInSeq = 0

	c.requestBuilder = NewRequestBuilder(c.config)

	c.stopCh = make(chan struct{})
	c.stopOnce = sync.Once{}

	go c.receiveMessages(conn, c.stopCh)

	if err := c.sendInit(); err != nil {
		c.disconnect()
		return err
	}

	c.startPing(c.stopCh)

	c.log.Infof("Connected to WebSocket")
	return nil
}

func (c *Connection) sendInit() error {
	response, err := c.sendAndReceive(c.requestBuilder.Init(), 10*time.Second)
	if err != nil {
		return err
	}

	if opcode, _ := parseInt(response["opcode"]); opcode != int(INIT) {
		return NewInvalidResponseError("invalid initialization response")
	}

	return nil
}

func (c *Connection) Authenticate(chatsCount int) (WebSocketPayload, error) {
	if !c.connected.Load() {
		return nil, NewConnectionError("WebSocket not connected")
	}

	response, err := c.sendAndReceive(c.requestBuilder.Authenticate(chatsCount, c.interactive()), 10*time.Second)
	if err != nil {
		var serverErr *ServerError
		if errors.As(err, &serverErr) && sessionErrorCodes[serverErr.Code] {
			message := serverErr.LocalizedMessage
			if message == "" {
				message = serverErr.Message
			}
			return nil, NewInvalidTokenError(serverErr.Code, message)
		}
		return nil, err
	}

	if opcode, _ := parseInt(response["opcode"]); opcode != int(AUTH) {
		return nil, NewInvalidResponseError("authentication failed: invalid response")
	}

	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return nil, NewInvalidTokenError("", "invalid response payload")
	}

	if _, hasProfile := payload["profile"]; !hasProfile {
		return nil, NewInvalidTokenError("", "no profile data")
	}

	return response, nil
}

func (c *Connection) startPing(stopCh <-chan struct{}) {
	c.mu.Lock()
	c.lastPongTime = time.Now()
	c.mu.Unlock()

	ticker := time.NewTicker(pingInterval)
	c.pingTicker = ticker

	go func() {
		defer ticker.Stop()
		defer func() {
			if r := recover(); r != nil {
				c.log.Errorf("PANIC in ping goroutine: %v", r)
			}
		}()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if !c.connected.Load() {
					return
				}

				c.mu.RLock()
				lastPong := c.lastPongTime
				c.mu.RUnlock()

				if time.Since(lastPong) > c.config.PingTimeout {
					c.log.Warnf("Ping timeout: server did not respond for %v, initiating reconnect", time.Since(lastPong).Round(time.Second))
					c.connected.Store(false)
					if c.conn != nil {
						c.conn.Close()
					}
					go c.HandleReconnect("Ping timeout: server stopped responding")
					return
				}

				if err := c.send(c.requestBuilder.Ping(c.interactive())); err != nil {
					c.log.Warnf("Ping failed: %v", err)
					return
				}
			}
		}
	}()
}

func (c *Connection) receiveMessages(conn *websocket.Conn, stopCh <-chan struct{}) {
	defer c.closeStopCh()
	defer func() {
		if r := recover(); r != nil {
			c.log.Errorf("PANIC in receiveMessages: %v", r)
			if c.connected.Swap(false) {
				go c.HandleReconnect(fmt.Sprintf("panic in receiveMessages: %v", r))
			}
		}
	}()

	for {
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			if c.connected.Swap(false) {
				c.log.Warnf("WebSocket read error: %v", err)
				go c.HandleReconnect("WebSocket connection closed")
			}
			return
		}

		if messageType != websocket.BinaryMessage {
			c.log.Debugf("Ignoring non-binary WebSocket message (type %d)", messageType)
			continue
		}

		payload, err := decodeFrame(message)
		if err != nil {
			c.log.Warnf("Failed to parse message: %v", err)
			continue
		}

		if c.protocolLog.Enabled(LevelTrace) || len(c.clientFromHandlers()) > 0 {
			logged := formatPayloadForLog(payload)
			c.protocolLog.Tracef("↓ %s", logged)
			for _, handler := range c.clientFromHandlers() {
				handler(logged)
			}
		}

		c.mu.Lock()
		c.lastPongTime = time.Now()
		c.mu.Unlock()

		cmd, _ := parseInt(payload["cmd"])
		seq, _ := parseInt(payload["seq"])

		if cmd == CmdRequest {
			if seq <= c.lastInSeq {
				continue
			}
			c.lastInSeq = seq
			c.acknowledge(payload, seq)
		}

		if cmd == CmdResponse || cmd == CmdError {
			c.mu.Lock()
			if future, exists := c.responseFutures[seq]; exists {
				select {
				case future <- payload:
				default:
				}
				delete(c.responseFutures, seq)
			}
			c.mu.Unlock()
			continue
		}

		select {
		case c.messageQueue <- payload:
		case <-stopCh:
			return
		default:
			c.log.Warnf("Message queue full, dropping message")
		}
	}
}

func (c *Connection) acknowledge(payload WebSocketPayload, seq int) {
	opcode, _ := parseInt(payload["opcode"])
	var ack WebSocketPayload

	switch Opcode(opcode) {
	case PING:
		ack = c.requestBuilder.Acknowledge(seq, PING, nil)
	case ON_MESSAGE:
		data, _ := payload["payload"].(map[string]interface{})
		message, _ := data["message"].(map[string]interface{})
		if data == nil || message == nil {
			return
		}
		ack = c.requestBuilder.Acknowledge(seq, ON_MESSAGE, orderedMap{
			{"chatId", MaxID(ParseID(data["chatId"]))},
			{"messageId", MaxID(ParseID(message["id"]))},
		})
	default:
		return
	}

	if err := c.send(ack); err != nil {
		c.log.Warnf("Failed to acknowledge opcode %d: %v", opcode, err)
	}
}

func (c *Connection) send(payload WebSocketPayload) error {
	if !c.connected.Load() {
		return NewConnectionError("WebSocket not connected")
	}

	cmd, _ := parseInt(payload["cmd"])
	seq, _ := parseInt(payload["seq"])
	opcode, _ := parseInt(payload["opcode"])

	data, err := encodeFrame(cmd, seq, opcode, payload["payload"])
	if err != nil {
		return err
	}

	if c.protocolLog.Enabled(LevelTrace) || len(c.clientToHandlers()) > 0 {
		logged := formatPayloadForLog(payload)
		c.protocolLog.Tracef("↑ %s", logged)
		for _, handler := range c.clientToHandlers() {
			handler(logged)
		}
	}

	c.writeMu.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(websocketWriteTimeout))
	err = c.conn.WriteMessage(websocket.BinaryMessage, data)
	c.writeMu.Unlock()
	if err != nil {
		return NewConnectionError("failed to send: " + err.Error())
	}

	if cmd == CmdRequest && seq >= maxSeq {
		c.log.Infof("Request sequence limit reached, reopening the connection")
		c.conn.Close()
	}

	return nil
}

func (c *Connection) clientFromHandlers() []func(string) {
	if c.client == nil {
		return nil
	}
	return c.client.GetFromWebSocketHandlers()
}

func (c *Connection) clientToHandlers() []func(string) {
	if c.client == nil {
		return nil
	}
	return c.client.GetToWebSocketHandlers()
}

func formatPayloadForLog(payload WebSocketPayload) string {
	data, err := json.Marshal(redactValue(map[string]interface{}(payload), ""))
	if err != nil {
		return fmt.Sprintf("<unavailable: %v>", err)
	}
	return string(data)
}

func redactValue(value interface{}, key string) interface{} {
	if strings.EqualFold(key, "token") {
		return "<hidden>"
	}
	switch v := value.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(v))
		for k, item := range v {
			result[k] = redactValue(item, k)
		}
		return result
	case orderedMap:
		result := make(orderedMap, len(v))
		for i, field := range v {
			result[i] = orderedField{field.Key, redactValue(field.Value, field.Key)}
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = redactValue(item, key)
		}
		return result
	case []orderedMap:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = redactValue(item, key)
		}
		return result
	case []byte:
		return fmt.Sprintf("<%d bytes>", len(v))
	}
	return value
}

func (c *Connection) sendAndReceive(payload WebSocketPayload, timeout time.Duration) (WebSocketPayload, error) {
	if !c.connected.Load() {
		return nil, NewConnectionError("WebSocket not connected")
	}

	seq, ok := parseInt(payload["seq"])
	if !ok {
		return nil, NewConnectionError("payload missing seq field")
	}
	responseChan := make(chan WebSocketPayload, 1)

	c.mu.Lock()
	c.responseFutures[seq] = responseChan
	c.mu.Unlock()

	if err := c.send(payload); err != nil {
		c.mu.Lock()
		delete(c.responseFutures, seq)
		c.mu.Unlock()
		return nil, err
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case response, ok := <-responseChan:
		if !ok {
			return nil, NewConnectionError("connection lost while waiting for response")
		}
		if cmd, _ := parseInt(response["cmd"]); cmd == CmdError {
			return nil, newServerError(response["payload"])
		}
		return response, nil
	case <-timer.C:
		c.mu.Lock()
		delete(c.responseFutures, seq)
		c.mu.Unlock()
		return nil, NewTimeoutError("request timeout")
	}
}

func (c *Connection) Receive() (WebSocketPayload, error) {
	select {
	case payload, ok := <-c.messageQueue:
		if !ok {
			return nil, NewConnectionError("message queue closed")
		}
		return payload, nil
	case <-c.stopCh:
		return nil, NewConnectionError("receiver stopped")
	}
}

func (c *Connection) HandleReconnect(reason string) {
	c.reconnectLock.Lock()

	if c.manualStop {
		c.manualStop = false
		c.connected.Store(false)
		c.reconnectLock.Unlock()
		return
	}

	if c.performingReconnect {
		c.log.Debugf("Reconnect already in progress, skipping duplicate call")
		c.reconnectLock.Unlock()
		return
	}

	c.performingReconnect = true
	c.reconnectLock.Unlock()

	c.mu.Lock()
	for seq, ch := range c.responseFutures {
		close(ch)
		delete(c.responseFutures, seq)
	}
	c.mu.Unlock()

	if c.client != nil {
		for _, handler := range c.client.GetDisconnectedHandlers() {
			handler(reason)
		}
		for _, handler := range c.client.GetBeforeReconnectHandlers() {
			handler(reason)
		}
	}

	c.reconnectAttempts++
	c.log.Infof("Reconnect attempt #%d due to: %s", c.reconnectAttempts, reason)

	delay := c.currentDelay
	if c.currentDelay < c.maxBackoffDelay {
		c.currentDelay = time.Duration(float64(c.currentDelay) * reconnectDelayMultiplier)
		if c.currentDelay > c.maxBackoffDelay {
			c.currentDelay = c.maxBackoffDelay
		}
	}

	if delay > 0 {
		time.Sleep(delay)
	}

	if c.conn != nil {
		c.conn.Close()
	}
	c.connected.Store(false)

	for {
		if err := c.Connect(); err != nil {
			c.log.Warnf("Reconnect failed: %v, retrying...", err)
			retryDelay := time.Duration(float64(c.currentDelay) * 1.5)
			time.Sleep(retryDelay)
			continue
		}

		if c.client != nil {
			response, err := c.Authenticate(authChatsCount)
			if err != nil {
				c.log.Warnf("Authentication after reconnect failed: %v", err)
				c.disconnect()
				if IsAuthenticationError(err) {
					c.client.ReportAuthenticationFailure(err)
					c.WaitForCredentials()
				} else {
					time.Sleep(2 * time.Second)
				}
				continue
			}

			c.client.ReportAuthenticationSuccess()

			if payload, ok := response["payload"].(map[string]interface{}); ok {
				c.client.SetMe(parseProfile(payload))
				if chatsData, ok := payload["chats"].([]interface{}); ok {
					chats := parseChats(castToMapArray(chatsData))
					c.client.SetChats(chats)
				}
			}
			c.client.SetConnectionTime(time.Now())

			for _, handler := range c.client.GetAfterReconnectHandlers() {
				handler()
			}
		}

		break
	}

	c.reconnectAttempts = 0
	c.currentDelay = defaultReconnectDelay

	c.reconnectLock.Lock()
	c.performingReconnect = false
	c.reconnectLock.Unlock()
}

func (c *Connection) disconnect() {
	c.connected.Store(false)
	c.closeStopCh()
	if c.conn != nil {
		c.conn.Close()
	}
}

func (c *Connection) WaitForCredentials() {
	c.log.Infof("Waiting %v before the next authorization attempt, update the token of the account in %s to restore the session", c.config.AuthRetryInterval, c.config.EnvPath)
	time.Sleep(c.config.AuthRetryInterval)
	if err := c.config.ReloadCredentials(); err != nil {
		c.log.Errorf("Failed to reload credentials: %v", err)
	}
}

func castToMapArray(arr []interface{}) []map[string]interface{} {
	result := make([]map[string]interface{}, len(arr))
	for i, item := range arr {
		if m, ok := item.(map[string]interface{}); ok {
			result[i] = m
		}
	}
	return result
}

func (c *Connection) Close() {
	c.reconnectLock.Lock()
	c.manualStop = true
	c.reconnectLock.Unlock()

	if c.stopCh != nil {
		c.closeStopCh()
	}

	if c.conn != nil && c.connected.Load() {
		c.conn.Close()
	}
	c.connected.Store(false)
	c.requestBuilder = NewRequestBuilder(c.config)

	if c.pingTicker != nil {
		c.pingTicker.Stop()
	}

	oldQueue := c.messageQueue
	c.messageQueue = make(chan WebSocketPayload, 1000)
	close(oldQueue)
	for range oldQueue {
	}

	c.mu.Lock()
	for seq, ch := range c.responseFutures {
		close(ch)
		delete(c.responseFutures, seq)
	}
	c.mu.Unlock()

	c.reconnectAttempts = 0
	c.currentDelay = defaultReconnectDelay
	c.performingReconnect = false
}

func (c *Connection) IsConnected() bool {
	return c.connected.Load()
}

func (c *Connection) IsReconnecting() bool {
	c.reconnectLock.Lock()
	defer c.reconnectLock.Unlock()
	return c.performingReconnect
}

func (c *Connection) GetRequestBuilder() *RequestBuilder {
	return c.requestBuilder
}
