package src

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

type Client struct {
	config            *Config
	connection        *Connection
	me                *Me
	chats             []Chat
	connectionTime    time.Time
	disconnectionTime time.Time

	messageHandlers         []func(Message)
	deletedHandlers         []func(Message)
	deletedIDsHandlers      []func(chatID int, messageIDs []int)
	editedHandlers          []func(Message)
	beforeReconnectHandlers []func(string)
	afterReconnectHandlers  []func()
	disconnectedHandlers    []func(string)
	authFailureHandlers     []func(error)
	authRestoredHandlers    []func()
	authFailureReported     bool
	startHandlers           []func()
	stopHandlers            []func()
	connectedHandlers       []func()
	fromWebSocketHandlers   []func(string)
	toWebSocketHandlers     []func(string)

	openChatID  int
	hasOpenChat bool

	attachWaiters map[string]chan struct{}

	log *Logger

	mu       sync.RWMutex
	running  bool
	stopping bool
}

func NewClient(config *Config) *Client {
	return &Client{
		config:                  config,
		connection:              NewConnection(config, nil),
		me:                      nil,
		chats:                   []Chat{},
		messageHandlers:         []func(Message){},
		deletedHandlers:         []func(Message){},
		editedHandlers:          []func(Message){},
		beforeReconnectHandlers: []func(string){},
		afterReconnectHandlers:  []func(){},
		disconnectedHandlers:    []func(string){},
		authFailureHandlers:     []func(error){},
		authRestoredHandlers:    []func(){},
		startHandlers:           []func(){},
		stopHandlers:            []func(){},
		connectedHandlers:       []func(){},
		fromWebSocketHandlers:   []func(string){},
		toWebSocketHandlers:     []func(string){},
		log:                     config.Logger("max"),
	}
}

func (c *Client) OnMessage(handler func(Message)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messageHandlers = append(c.messageHandlers, handler)
}

func (c *Client) OnDeleted(handler func(Message)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deletedHandlers = append(c.deletedHandlers, handler)
}

func (c *Client) OnDeletedIDs(handler func(chatID int, messageIDs []int)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deletedIDsHandlers = append(c.deletedIDsHandlers, handler)
}

func (c *Client) OnEdited(handler func(Message)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.editedHandlers = append(c.editedHandlers, handler)
}

func (c *Client) OnBeforeReconnect(handler func(string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.beforeReconnectHandlers = append(c.beforeReconnectHandlers, handler)
}

func (c *Client) OnAfterReconnect(handler func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.afterReconnectHandlers = append(c.afterReconnectHandlers, handler)
}

func (c *Client) OnDisconnected(handler func(string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disconnectedHandlers = append(c.disconnectedHandlers, handler)
}

func (c *Client) OnAuthenticationFailure(handler func(error)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authFailureHandlers = append(c.authFailureHandlers, handler)
}

func (c *Client) OnAuthenticationRestored(handler func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.authRestoredHandlers = append(c.authRestoredHandlers, handler)
}

func (c *Client) ReportAuthenticationFailure(err error) {
	c.mu.Lock()
	if c.authFailureReported {
		c.mu.Unlock()
		return
	}
	c.authFailureReported = true
	handlers := append([]func(error){}, c.authFailureHandlers...)
	c.mu.Unlock()

	for _, handler := range handlers {
		handler(err)
	}
}

func (c *Client) ReportAuthenticationSuccess() {
	c.mu.Lock()
	if !c.authFailureReported {
		c.mu.Unlock()
		return
	}
	c.authFailureReported = false
	handlers := append([]func(){}, c.authRestoredHandlers...)
	c.mu.Unlock()

	for _, handler := range handlers {
		handler()
	}
}

func (c *Client) OnStart(handler func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startHandlers = append(c.startHandlers, handler)
}

func (c *Client) OnStop(handler func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopHandlers = append(c.stopHandlers, handler)
}

func (c *Client) OnConnected(handler func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connectedHandlers = append(c.connectedHandlers, handler)
}

func (c *Client) OnFromWebSocket(handler func(string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fromWebSocketHandlers = append(c.fromWebSocketHandlers, handler)
}

func (c *Client) OnToWebSocket(handler func(string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.toWebSocketHandlers = append(c.toWebSocketHandlers, handler)
}

func (c *Client) GetFromWebSocketHandlers() []func(string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.fromWebSocketHandlers
}

func (c *Client) GetToWebSocketHandlers() []func(string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.toWebSocketHandlers
}

func (c *Client) GetDisconnectedHandlers() []func(string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.disconnectedHandlers
}

func (c *Client) GetBeforeReconnectHandlers() []func(string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.beforeReconnectHandlers
}

func (c *Client) GetAfterReconnectHandlers() []func() {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.afterReconnectHandlers
}

func (c *Client) SetMe(me Me) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.me = &me
}

func (c *Client) SetChats(chats []Chat) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chats = chats
}

func (c *Client) SetConnectionTime(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connectionTime = t
}

func (c *Client) Connect() error {
	if err := c.connection.Connect(); err != nil {
		return err
	}

	response, err := c.connection.Authenticate(authChatsCount)
	if err != nil {
		c.connection.disconnect()
		return err
	}

	rawPayload, ok := response["payload"].(map[string]interface{})
	if !ok {
		c.connection.disconnect()
		return fmt.Errorf("authentication response missing payload")
	}
	profile := parseProfile(rawPayload)
	c.mu.Lock()
	c.me = &profile
	if chatsData, ok := rawPayload["chats"].([]interface{}); ok {
		c.chats = parseChats(castToMapArray(chatsData))
	}
	c.connectionTime = time.Now()
	c.mu.Unlock()

	for _, handler := range c.connectedHandlers {
		handler()
	}

	c.connection.client = c

	return nil
}

func (c *Client) Start() error {
	if c.running {
		return nil
	}

	delay := defaultReconnectDelay
	for {
		err := c.Connect()
		if err == nil {
			break
		}
		if !IsAuthenticationError(err) {
			c.log.Warnf("Failed to connect: %v, retrying in %v", err, delay)
			time.Sleep(delay)
			delay = min(delay*2, maxReconnectDelay)
			continue
		}
		c.log.Errorf("Authentication failed: %v", err)
		c.ReportAuthenticationFailure(err)
		c.connection.WaitForCredentials()
	}
	c.ReportAuthenticationSuccess()

	c.running = true
	c.stopping = false

	for _, handler := range c.startHandlers {
		handler()
	}

	go c.runEventLoop()

	return nil
}

func (c *Client) runEventLoop() {
	defer func() {
		if r := recover(); r != nil {
			c.log.Errorf("PANIC in runEventLoop: %v", r)
		}
	}()
	wasConnected := true
	for c.running && !c.stopping {
		if !c.connection.IsConnected() {
			if !c.connection.IsReconnecting() && wasConnected {
				wasConnected = false
				go c.connection.HandleReconnect("Connection lost")
			}
			time.Sleep(1 * time.Second)
			continue
		}

		wasConnected = true

		payload, err := c.connection.Receive()
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}

		opcode, _ := parseInt(payload["opcode"])
		switch Opcode(opcode) {
		case ON_MESSAGE:
			c.handleMessage(payload)
		case ON_MESSAGES_DELETE:
			c.handleMessagesDelete(payload)
		case NOTIF_ATTACH:
			c.handleAttachNotification(payload)
		}
	}
}

func (c *Client) handleMessage(messageData map[string]interface{}) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Errorf("PANIC in handleMessage: %v", r)
		}
	}()
	payload, ok := messageData["payload"].(map[string]interface{})
	if !ok {
		return
	}

	chatID := ParseID(payload["chatId"])
	messagePayload, ok := payload["message"].(map[string]interface{})
	if !ok {
		return
	}

	msg := parseMessage(messagePayload, chatID)

	switch msg.Status {
	case MessageStatusNORMAL:
		for _, handler := range c.messageHandlers {
			handler(msg)
		}
	case MessageStatusEDITED:
		for _, handler := range c.editedHandlers {
			handler(msg)
		}
	case MessageStatusREMOVED:
		for _, handler := range c.deletedHandlers {
			handler(msg)
		}
	}
}

func (c *Client) handleMessagesDelete(data map[string]interface{}) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Errorf("PANIC in handleMessagesDelete: %v", r)
		}
	}()
	payload, _ := data["payload"].(map[string]interface{})
	if payload == nil || ParseID(payload["postId"]) != 0 {
		return
	}

	chat, _ := payload["chat"].(map[string]interface{})
	chatID := ParseID(chat["id"])
	items, _ := payload["messageIds"].([]interface{})
	messageIDs := make([]int, 0, len(items))
	for _, item := range items {
		if id := ParseID(item); id != 0 {
			messageIDs = append(messageIDs, id)
		}
	}
	if len(messageIDs) == 0 {
		return
	}
	for _, handler := range c.deletedIDsHandlers {
		handler(chatID, messageIDs)
	}
}

func (c *Client) Stop() error {
	if !c.running {
		return nil
	}

	c.stopping = true
	c.running = false

	for _, handler := range c.stopHandlers {
		handler()
	}

	time.Sleep(200 * time.Millisecond)

	return c.Close()
}

func (c *Client) Close() error {
	if c.connection != nil {
		c.connection.Close()
	}
	c.disconnectionTime = time.Now()
	return nil
}

func (c *Client) IsAlive() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connection.IsConnected() && c.me != nil && c.running
}

func (c *Client) GetMe() *Me {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.me
}

func (c *Client) GetChats() []Chat {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.chats
}

func (c *Client) GetChat(chatID int) *Chat {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, chat := range c.chats {
		if chat.ID == chatID {
			return &chat
		}
	}
	return nil
}

func (c *Client) GetContacts(contactIDs []int) ([]Contact, error) {
	if !c.connection.IsConnected() {
		return nil, NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().GetContacts(contactIDs)
	response, err := c.connection.sendAndReceive(reqData, 10*time.Second)
	if err != nil {
		return nil, err
	}
	opcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if opcode != int(GET_CONTACTS) || cmd != 1 {
		return nil, NewInvalidResponseError("invalid contacts response")
	}
	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return nil, NewInvalidResponseError("invalid contacts response payload")
	}
	contactsData, ok := payload["contacts"].([]interface{})
	if !ok {
		return nil, NewInvalidResponseError("missing contacts in response")
	}
	return parseContacts(castToMapArray(contactsData)), nil
}

func (c *Client) GetMessages(chatID int, backward, forward int, fromTime *int64) ([]Message, error) {
	if !c.connection.IsConnected() {
		return nil, NewConnectionError("WebSocket not connected")
	}
	if fromTime == nil {
		now := time.Now().UnixNano() / 1e6
		fromTime = &now
	}
	reqData := c.connection.GetRequestBuilder().GetChatMessages(chatID, *fromTime, forward, backward)
	response, err := c.connection.sendAndReceive(reqData, 10*time.Second)
	if err != nil {
		return nil, err
	}
	opcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if opcode != int(GET_MESSAGES) || cmd != 1 {
		return nil, NewInvalidResponseError("invalid messages response")
	}
	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return nil, NewInvalidResponseError("invalid messages response payload")
	}
	messagesData, ok := payload["messages"].([]interface{})
	if !ok {
		return nil, NewInvalidResponseError("missing messages in response")
	}
	messages := make([]Message, len(messagesData))
	for i, msgData := range messagesData {
		if msgMap, ok := msgData.(map[string]interface{}); ok {
			messages[i] = parseMessage(msgMap, chatID)
		}
	}

	return messages, nil
}

func (c *Client) SubscribeToChat(chatID int) error {
	if !c.connection.IsConnected() {
		return NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().SubscribeToChat(chatID, true)
	return c.connection.send(reqData)
}

func (c *Client) UnsubscribeFromChat(chatID int) error {
	if !c.connection.IsConnected() {
		return NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().SubscribeToChat(chatID, false)
	return c.connection.send(reqData)
}

func (c *Client) GetVideoLink(videoAttachment Attachment, message Message) (string, error) {
	if !c.connection.IsConnected() {
		return "", NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().GetVideoLink(videoAttachment.VideoID, videoAttachment.Token, message.ChatID, message.ID)
	response, err := c.connection.sendAndReceive(reqData, 10*time.Second)
	if err != nil {
		return "", err
	}
	opcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if opcode != int(GET_VIDEO) || cmd != 1 {
		return "", NewInvalidResponseError("invalid video link response")
	}
	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return "", NewInvalidResponseError("invalid video link response payload")
	}
	urls := []string{"MP4_1440", "MP4_1080", "MP4_720", "MP4_480", "MP4_360", "MP4_240", "MP4_144"}
	for _, key := range urls {
		if url, ok := payload[key].(string); ok && url != "" {
			return url, nil
		}
	}
	return "", NewInvalidResponseError("no URL in video link response")
}

func (c *Client) GetConfig() *Config {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.config
}

func (c *Client) GetFileLink(fileAttachment Attachment, message Message) (string, error) {
	if !c.connection.IsConnected() {
		return "", NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().GetFileLink(fileAttachment.FileID, message.ChatID, message.ID)
	response, err := c.connection.sendAndReceive(reqData, 10*time.Second)
	if err != nil {
		return "", err
	}
	opcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if opcode != int(GET_FILE) || cmd != 1 {
		return "", NewInvalidResponseError("invalid file link response")
	}
	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return "", NewInvalidResponseError("invalid file link response payload")
	}
	url, ok := payload["url"].(string)
	if !ok || url == "" {
		return "", NewInvalidResponseError("no URL in file link response")
	}
	return url, nil
}

func (c *Client) GetChatInfo(chatIDs []int) ([]Chat, error) {
	if !c.connection.IsConnected() {
		return nil, NewConnectionError("WebSocket not connected")
	}
	reqData := c.connection.GetRequestBuilder().GetChats(chatIDs)
	response, err := c.connection.sendAndReceive(reqData, 10*time.Second)
	if err != nil {
		return nil, err
	}
	opcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if opcode != int(GET_CHATS) || cmd != 1 {
		return nil, NewInvalidResponseError("invalid chats response")
	}
	payload, ok := response["payload"].(map[string]interface{})
	if !ok {
		return nil, NewInvalidResponseError("invalid chats response payload")
	}
	chatsData, ok := payload["chats"].([]interface{})
	if !ok {
		return nil, NewInvalidResponseError("missing chats in response")
	}
	return parseChats(castToMapArray(chatsData)), nil
}

const maxStoriesOwners = 30

func (c *Client) EmulateWebClient() {
	if !c.config.ClientEmulation || !c.connection.IsConnected() {
		return
	}

	me := c.GetMe()
	chats := c.GetChats()

	chatIDs := make([]int, 0, len(chats))
	contactSet := map[int]struct{}{}
	for _, chat := range chats {
		chatIDs = append(chatIDs, chat.ID)
		for userID := range chat.Participants {
			if me == nil || userID != me.ID {
				contactSet[userID] = struct{}{}
			}
		}
	}
	contactIDs := make([]int, 0, len(contactSet))
	for userID := range contactSet {
		contactIDs = append(contactIDs, userID)
	}

	rb := c.connection.GetRequestBuilder()
	requests := []WebSocketPayload{rb.GetChats([]int{0})}
	if len(chatIDs) > 0 {
		requests = append(requests, rb.GetChats(chatIDs))
	}
	if me != nil {
		requests = append(requests, rb.GetContacts([]int{me.ID}))
	}
	requests = append(requests,
		rb.SyncBanners(),
		rb.Ping(c.connection.interactive()),
		rb.GetStories(len(chats)),
		rb.SyncFolders(),
		rb.SyncAssets("STICKER"),
		rb.SyncAssets("FAVORITE_STICKER"),
		rb.SyncAssets("REACTION"),
		rb.SyncAssets("ANIMOJI_SET"),
	)
	if len(contactIDs) > 0 {
		owners := contactIDs
		if len(owners) > maxStoriesOwners {
			owners = owners[:maxStoriesOwners]
		}
		requests = append(requests, rb.GetStoriesPreviews(owners), rb.GetPresence(contactIDs))
	}

	c.log.Debugf("Client emulation: sending %d service requests", len(requests))
	for _, request := range requests {
		if err := c.connection.send(request); err != nil {
			c.log.Warnf("Client emulation request failed: %v", err)
			return
		}
		time.Sleep(time.Duration(5+rand.Intn(40)) * time.Millisecond)
	}
}

func (c *Client) OpenChat(chatID int) {
	if !c.config.ClientEmulation || !c.connection.IsConnected() {
		return
	}

	c.mu.Lock()
	previous := c.openChatID
	hadPrevious := c.hasOpenChat
	c.openChatID = chatID
	c.hasOpenChat = true
	c.mu.Unlock()

	if hadPrevious && previous != chatID {
		if err := c.UnsubscribeFromChat(previous); err != nil {
			c.log.Warnf("Failed to unsubscribe from chat %d: %v", previous, err)
		}
	}
	if !hadPrevious || previous != chatID {
		if err := c.SubscribeToChat(chatID); err != nil {
			c.log.Warnf("Failed to subscribe to chat %d: %v", chatID, err)
		}
	}
}

func (c *Client) ResetOpenChat() {
	c.mu.Lock()
	c.hasOpenChat = false
	c.mu.Unlock()
}

func (c *Client) MarkAsRead(message Message) {
	if !c.config.ReadMessages {
		return
	}
	if me := c.GetMe(); me != nil && message.SenderID == me.ID {
		return
	}

	go func() {
		delay := c.config.ReadMessagesDelay
		if delay > 0 {
			delay += time.Duration(rand.Int63n(int64(delay)/2 + 1))
		}
		time.Sleep(delay)

		if !c.connection.IsConnected() {
			return
		}
		request := c.connection.GetRequestBuilder().ReadMessage(message.ChatID, message.ID, GetMessageTime(message))
		if _, err := c.connection.sendAndReceive(request, 10*time.Second); err != nil {
			c.log.Warnf("Failed to mark message %d as read: %v", message.ID, err)
		}
	}()
}
