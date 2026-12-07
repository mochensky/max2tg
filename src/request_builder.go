package src

import (
	"sync"
	"time"
)

type RequestBuilder struct {
	config    *Config
	seq       int
	sessionID int64
	mu        sync.Mutex
}

func NewRequestBuilder(config *Config) *RequestBuilder {
	return &RequestBuilder{
		config:    config,
		seq:       0,
		sessionID: time.Now().UnixMilli(),
	}
}

func (rb *RequestBuilder) buildBaseRequest(opcode Opcode, payload interface{}) WebSocketPayload {
	rb.mu.Lock()
	seq := rb.seq
	rb.seq++
	rb.mu.Unlock()

	return WebSocketPayload{
		"cmd":     0,
		"seq":     seq,
		"opcode":  int(opcode),
		"payload": payload,
	}
}

func (rb *RequestBuilder) Acknowledge(seq int, opcode Opcode, payload interface{}) WebSocketPayload {
	return WebSocketPayload{
		"cmd":     1,
		"seq":     seq,
		"opcode":  int(opcode),
		"payload": payload,
	}
}

func (rb *RequestBuilder) Init() WebSocketPayload {
	ua := rb.config.UserAgent
	payload := orderedMap{
		{"userAgent", orderedMap{
			{"deviceType", "WEB"},
			{"pushDeviceType", "WEBPUSH"},
			{"locale", ua.Locale},
			{"deviceLocale", ua.DeviceLocale},
			{"osVersion", ua.OSVersion},
			{"deviceName", ua.DeviceName},
			{"headerUserAgent", ua.UserAgent},
			{"isPwa", false},
			{"appVersion", ua.AppVersion},
			{"screen", ua.Screen},
			{"timezone", ua.Timezone},
		}},
		{"deviceId", rb.config.DeviceID},
		{"clientSessionId", MaxID(rb.sessionID)},
	}
	return rb.buildBaseRequest(INIT, payload)
}

func (rb *RequestBuilder) interactive() bool {
	return !rb.config.GhostMode
}

func (rb *RequestBuilder) Ping() WebSocketPayload {
	payload := orderedMap{
		{"interactive", rb.interactive()},
	}
	return rb.buildBaseRequest(PING, payload)
}

func (rb *RequestBuilder) Authenticate(chatsCount int) WebSocketPayload {
	payload := orderedMap{
		{"token", rb.config.Token},
		{"chatsCount", chatsCount},
		{"interactive", rb.interactive()},
		{"chatsSync", 0},
		{"contactsSync", 0},
		{"presenceSync", 0},
		{"draftsSync", 0},
	}
	return rb.buildBaseRequest(AUTH, payload)
}

func (rb *RequestBuilder) ReadMessage(chatID, messageID int, mark int64) WebSocketPayload {
	payload := orderedMap{
		{"type", "READ_MESSAGE"},
		{"chatId", MaxID(chatID)},
		{"messageId", MaxID(messageID)},
		{"mark", mark},
	}
	return rb.buildBaseRequest(CHAT_MARK, payload)
}

func (rb *RequestBuilder) SendMessage(chatID int, cid int64, text string, elements []orderedMap, replyTo int64, attaches []orderedMap) WebSocketPayload {
	message := orderedMap{}
	if text != "" {
		message = append(message, orderedField{"text", text})
	}
	message = append(message, orderedField{"cid", MaxID(cid)})
	if text != "" {
		message = append(message, orderedField{"elements", nonNilElements(elements)})
	}
	if replyTo != 0 {
		message = append(message, orderedField{"link", orderedMap{
			{"type", "REPLY"},
			{"messageId", MaxID(replyTo)},
		}})
	}
	message = append(message, orderedField{"attaches", nonNilElements(attaches)})

	payload := orderedMap{
		{"chatId", MaxID(chatID)},
		{"message", message},
		{"notify", true},
	}
	return rb.buildBaseRequest(SEND_MESSAGE, payload)
}

func (rb *RequestBuilder) EditMessage(chatID int, messageID int64, text string, elements []orderedMap, attaches []orderedMap) WebSocketPayload {
	payload := orderedMap{
		{"chatId", MaxID(chatID)},
		{"messageId", MaxID(messageID)},
		{"text", text},
		{"elements", nonNilElements(elements)},
		{"attachments", nonNilElements(attaches)},
	}
	return rb.buildBaseRequest(EDIT_MESSAGE, payload)
}

func (rb *RequestBuilder) Typing(chatID int, kind string) WebSocketPayload {
	payload := orderedMap{
		{"chatId", MaxID(chatID)},
		{"type", kind},
	}
	return rb.buildBaseRequest(TYPING, payload)
}

func (rb *RequestBuilder) UploadURL(opcode Opcode) WebSocketPayload {
	payload := orderedMap{
		{"count", 1},
	}
	return rb.buildBaseRequest(opcode, payload)
}

func nonNilElements(elements []orderedMap) []orderedMap {
	if elements == nil {
		return []orderedMap{}
	}
	return elements
}

func (rb *RequestBuilder) GetContacts(contactIDs []int) WebSocketPayload {
	payload := orderedMap{
		{"contactIds", toMaxIDs(contactIDs)},
	}
	return rb.buildBaseRequest(GET_CONTACTS, payload)
}

func (rb *RequestBuilder) GetChatMessages(chatID int, fromTime int64, forward, backward int) WebSocketPayload {
	payload := orderedMap{
		{"chatId", MaxID(chatID)},
		{"from", fromTime},
		{"forward", forward},
		{"backward", backward},
		{"getMessages", true},
	}
	return rb.buildBaseRequest(GET_MESSAGES, payload)
}

func (rb *RequestBuilder) GetVideoLink(videoID int, token string, chatID, messageID int) WebSocketPayload {
	payload := orderedMap{
		{"videoId", MaxID(videoID)},
	}
	if token != "" {
		payload = append(payload, orderedField{"token", token})
	}
	payload = append(payload,
		orderedField{"chatId", MaxID(chatID)},
		orderedField{"messageId", MaxID(messageID)},
	)
	return rb.buildBaseRequest(GET_VIDEO, payload)
}

func (rb *RequestBuilder) GetFileLink(fileID, chatID, messageID int) WebSocketPayload {
	payload := orderedMap{
		{"fileId", MaxID(fileID)},
		{"chatId", MaxID(chatID)},
		{"messageId", MaxID(messageID)},
	}
	return rb.buildBaseRequest(GET_FILE, payload)
}

func (rb *RequestBuilder) SubscribeToChat(chatID int, subscribe bool) WebSocketPayload {
	payload := orderedMap{
		{"chatId", MaxID(chatID)},
		{"subscribe", subscribe},
	}
	return rb.buildBaseRequest(SUBSCRIBE_CHAT, payload)
}

func (rb *RequestBuilder) GetChats(chatIDs []int) WebSocketPayload {
	payload := orderedMap{
		{"chatIds", toMaxIDs(chatIDs)},
	}
	return rb.buildBaseRequest(GET_CHATS, payload)
}

func (rb *RequestBuilder) GetPresence(contactIDs []int) WebSocketPayload {
	payload := orderedMap{
		{"contactIds", toMaxIDs(contactIDs)},
	}
	return rb.buildBaseRequest(GET_PRESENCE, payload)
}

func (rb *RequestBuilder) SyncBanners() WebSocketPayload {
	payload := orderedMap{
		{"bannersSync", 0},
	}
	return rb.buildBaseRequest(SYNC_BANNERS, payload)
}

func (rb *RequestBuilder) GetStories(count int) WebSocketPayload {
	payload := orderedMap{
		{"cursor", "0"},
		{"count", count},
	}
	return rb.buildBaseRequest(GET_STORIES, payload)
}

func (rb *RequestBuilder) GetStoriesPreviews(ownerIDs []int) WebSocketPayload {
	owners := make([]orderedMap, len(ownerIDs))
	for i, id := range ownerIDs {
		owners[i] = orderedMap{
			{"type", 0},
			{"ownerId", MaxID(id)},
		}
	}
	payload := orderedMap{
		{"owners", owners},
	}
	return rb.buildBaseRequest(GET_STORIES_PREVIEWS, payload)
}

func (rb *RequestBuilder) SyncFolders() WebSocketPayload {
	payload := orderedMap{
		{"folderSync", 0},
	}
	return rb.buildBaseRequest(SYNC_FOLDERS, payload)
}

func (rb *RequestBuilder) SyncAssets(assetType string) WebSocketPayload {
	payload := orderedMap{
		{"type", assetType},
		{"sync", 0},
	}
	return rb.buildBaseRequest(SYNC_ASSETS, payload)
}

func (rb *RequestBuilder) Seq() int {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	return rb.seq
}
