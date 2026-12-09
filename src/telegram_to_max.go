package src

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	minTypingDuration = 800 * time.Millisecond
	maxTypingDuration = 5 * time.Second
	typingPerRune     = 50 * time.Millisecond
	onlineDuration    = 60 * time.Second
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
	b.telegramMu.Lock()
	defer b.telegramMu.Unlock()
	if b.stopping.Load() {
		return
	}
	b.telegramJobs = append(b.telegramJobs, job)
	if !b.telegramRunning {
		b.telegramRunning = true
		go b.runTelegramQueue()
	}
}

func (b *Bridge) runTelegramQueue() {
	for {
		b.telegramMu.Lock()
		if len(b.telegramJobs) == 0 || b.stopping.Load() {
			b.telegramRunning = false
			b.telegramMu.Unlock()
			return
		}
		b.active.Add(1)
		job := b.telegramJobs[0]
		b.telegramJobs[0] = nil
		b.telegramJobs = b.telegramJobs[1:]
		b.telegramMu.Unlock()

		b.handleTelegramJob(job)
		b.active.Done()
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

	if job.Edited {
		b.editFromTelegram(first, job.Route)
		return
	}
	b.sendFromTelegram(job.Messages, job.Route)
}

func (b *Bridge) editFromTelegram(message *TelegramMessage, route ChatRoute) {
	stored, err := b.db.MessageByTelegramID(b.accountID, route.TelegramChatID, int64(message.MessageID))
	if err != nil || stored == nil || stored.Direction != DirectionTelegramToMax {
		b.log.Debugf("Edited Telegram message %d was not sent to MAX, skipping", message.MessageID)
		return
	}

	var attaches []orderedMap
	if current, err := b.client.FindMessage(route.MaxChatID, stored.MaxMessageID, stored.SentAt); err != nil {
		b.log.Warnf("Failed to get MAX message %d before editing: %v", stored.MaxMessageID, err)
	} else if current != nil {
		attaches = requestAttaches(current.Attaches)
	}

	text, entities := message.Content()
	b.showOnline()
	b.client.OpenChat(route.MaxChatID)
	if err := b.client.EditMessage(route.MaxChatID, stored.MaxMessageID, text, telegramEntitiesToElements(entities), attaches); err != nil {
		b.reportTelegramFailure(message, route, err)
		return
	}

	b.db.MarkMessageEdited(stored.ID, message.EditDate*1000)
	b.log.Infof("Telegram message %d edited in MAX (ID %d)", message.MessageID, stored.MaxMessageID)
}

func (b *Bridge) showOnline() {
	if b.config.GhostMode && b.config.TelegramToMax.ShowOnline {
		b.client.connection.ShowOnline(onlineDuration)
	}
}

func (b *Bridge) prepareMaxChat(chatID int, kind, text string) {
	b.showOnline()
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

func (b *Bridge) uploadTelegramMedia(media *TelegramMedia) (orderedMap, error) {
	reader, size, err := b.sender.OpenFile(media.FileID)
	if err != nil {
		return nil, fmt.Errorf("failed to download %s from Telegram: %w", strings.ToLower(media.Kind), err)
	}
	defer reader.Close()

	upload := MaxUpload{
		Name:        media.Name,
		ContentType: media.ContentType,
		Size:        size,
		Open: func() (io.ReadCloser, error) {
			return io.NopCloser(reader), nil
		},
	}

	b.log.Debugf("Uploading %s %s (%d bytes) to MAX", strings.ToLower(media.Kind), media.Name, size)
	switch media.Kind {
	case "PHOTO":
		return b.client.UploadPhoto(upload)
	case "VIDEO":
		return b.client.UploadVideo(upload)
	default:
		return b.client.UploadFile(upload)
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

	var media []*TelegramMedia
	for _, message := range messages {
		if item := message.Media(); item != nil {
			media = append(media, item)
		} else if message.Sticker != nil {
			b.log.Infof("Stickers cannot be sent to MAX, Telegram message %d skipped", message.MessageID)
		}
	}

	if text == "" && len(media) == 0 {
		b.log.Debugf("Telegram message %d has nothing to send to MAX, skipping", first.MessageID)
		return
	}

	replyTo := b.maxReplyTarget(first, route)

	kind := "TEXT"
	if len(media) > 0 {
		kind = media[0].Kind
	}
	b.prepareMaxChat(route.MaxChatID, kind, text)

	var attaches []orderedMap
	for _, item := range media {
		attach, err := b.uploadTelegramMedia(item)
		if err != nil {
			b.reportTelegramFailure(first, route, err)
			return
		}
		attaches = append(attaches, attach)
	}

	cid := -time.Now().UnixMilli()
	b.pendingCIDs.Store(cid, struct{}{})
	defer b.pendingCIDs.Delete(cid)

	sent, err := b.client.SendMessage(route.MaxChatID, cid, text, telegramEntitiesToElements(entities), replyTo, attaches)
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
