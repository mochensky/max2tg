package src

import (
	"time"
	"unicode/utf8"
)

const (
	telegramQueueSize = 100
	minTypingDuration = 800 * time.Millisecond
	maxTypingDuration = 5 * time.Second
	typingPerRune     = 50 * time.Millisecond
)

var telegramEntityTypes = map[string]string{
	"bold":                  "STRONG",
	"italic":                "EMPHASIZED",
	"underline":             "UNDERLINE",
	"strikethrough":         "STRIKETHROUGH",
	"code":                  "MONOSPACED",
	"pre":                   "MONOSPACED",
	"blockquote":            "QUOTE",
	"expandable_blockquote": "QUOTE",
	"text_link":             "LINK",
}

func telegramEntitiesToElements(entities []TelegramEntity) []orderedMap {
	var elements []orderedMap
	for _, entity := range entities {
		elementType, ok := telegramEntityTypes[entity.Type]
		if !ok || entity.Length <= 0 {
			continue
		}
		element := orderedMap{{"type", elementType}}
		if elementType == "LINK" {
			element = append(element, orderedField{"attributes", orderedMap{{"url", entity.URL}}})
		}
		element = append(element, orderedField{"from", entity.Offset}, orderedField{"length", entity.Length})
		elements = append(elements, element)
	}
	return elements
}

func typingDuration(text string) time.Duration {
	duration := time.Duration(utf8.RuneCountInString(text)) * typingPerRune
	return min(max(duration, minTypingDuration), maxTypingDuration)
}

func (b *Bridge) EnqueueTelegram(job *TelegramJob) {
	select {
	case b.telegramQueue <- job:
	default:
		b.log.Warnf("Queue of Telegram messages is full, message %d skipped", job.Messages[0].MessageID)
	}
}

func (b *Bridge) runTelegramQueue() {
	for job := range b.telegramQueue {
		b.handleTelegramJob(job)
	}
}

func (b *Bridge) isAllowedTelegramUser(userID int64) bool {
	for _, allowed := range b.config.TelegramToMax.AllowedUsers {
		if allowed == userID {
			return true
		}
	}
	return false
}

func (b *Bridge) handleTelegramJob(job *TelegramJob) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Errorf("PANIC in handling of Telegram message: %v", r)
		}
	}()

	first := job.Messages[0]
	if !b.isAllowedTelegramUser(first.From.ID) {
		b.log.Debugf("Telegram user %d is not allowed to write to MAX, skipping message %d", first.From.ID, first.MessageID)
		return
	}

	b.sendFromTelegram(job.Messages, job.Route)
}

func (b *Bridge) prepareMaxChat(chatID int, kind, text string) {
	b.client.OpenChat(chatID)
	if err := b.client.ReadChat(chatID); err != nil {
		b.log.Warnf("Failed to read MAX chat %d before sending: %v", chatID, err)
	}
	if b.config.TelegramToMax.Typing {
		b.client.SendTyping(chatID, kind)
		time.Sleep(typingDuration(text))
	}
}

func (b *Bridge) reportTelegramFailure(message *TelegramMessage, route ChatRoute, err error) {
	b.log.Errorf("Failed to send Telegram message %d to MAX chat %d: %v", message.MessageID, route.MaxChatID, err)
	replyTo := message.MessageID
	if _, sendErr := b.sender.SendMessage(b.config.Formatter.SendFailed(err), route.MaxChatID, &replyTo); sendErr != nil {
		b.log.Warnf("Failed to report the error to Telegram: %v", sendErr)
	}
}

func (b *Bridge) maxReplyTarget(message *TelegramMessage, route ChatRoute) int64 {
	reply := message.ReplyTo()
	if reply == nil {
		return 0
	}
	stored, err := b.db.MessageByTelegramID(b.accountID, route.TelegramChatID, int64(reply.MessageID))
	if err != nil || stored == nil {
		return 0
	}
	return stored.MaxMessageID
}

func (b *Bridge) sendFromTelegram(messages []*TelegramMessage, route ChatRoute) {
	first := messages[0]

	var text string
	var entities []TelegramEntity
	for _, message := range messages {
		if text, entities = message.Content(); text != "" {
			break
		}
	}
	if text == "" {
		b.log.Debugf("Telegram message %d has nothing to send to MAX, skipping", first.MessageID)
		return
	}

	replyTo := b.maxReplyTarget(first, route)

	b.prepareMaxChat(route.MaxChatID, "TEXT", text)

	cid := -time.Now().UnixMilli()
	b.pendingCIDs.Store(cid, struct{}{})
	defer b.pendingCIDs.Delete(cid)

	sent, err := b.client.SendMessage(route.MaxChatID, cid, text, telegramEntitiesToElements(entities), replyTo, nil)
	if err != nil {
		b.reportTelegramFailure(first, route, err)
		return
	}

	ids := make([]int64, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, int64(message.MessageID))
	}

	stored := &StoredMessage{
		AccountID:          b.accountID,
		MaxChatID:          int64(route.MaxChatID),
		MaxMessageID:       int64(sent.ID),
		MaxSenderID:        int64(sent.SenderID),
		Direction:          DirectionTelegramToMax,
		TelegramChatID:     route.TelegramChatID,
		TelegramMessageIDs: ids,
		SentAt:             GetMessageTime(sent),
	}
	if err := b.db.SaveMessage(stored); err != nil {
		b.log.Errorf("Failed to save message %d to database: %v", sent.ID, err)
	}

	b.log.Infof("Telegram message %d sent to MAX chat %d with ID %d", first.MessageID, route.MaxChatID, sent.ID)
}
