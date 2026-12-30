package src

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Bridge struct {
	config       *Config
	client       *Client
	db           *Database
	sender       *TelegramSender
	accountID    int64
	userNames    *SafeMap
	channelNames *SafeIntMap
	chatTitles   *SafeIntMap
	pendingCIDs  sync.Map
	recent       *RecentMessages

	queuesMu       sync.Mutex
	queues         map[int]*maxChatQueue
	queuedMessages map[int]bool

	telegramMu      sync.Mutex
	telegramJobs    []*TelegramJob
	telegramRunning bool

	stopping atomic.Bool
	active   sync.WaitGroup

	log *Logger
}

func NewBridge(cfg *Config, db *Database, accountID int64) *Bridge {
	return &Bridge{
		config:         cfg,
		client:         NewClient(cfg),
		db:             db,
		sender:         NewTelegramSender(cfg.TGToken, cfg.ChatRoutes, cfg),
		accountID:      accountID,
		userNames:      NewSafeMap(),
		channelNames:   NewSafeIntMap(),
		chatTitles:     NewSafeIntMap(),
		recent:         NewRecentMessages(),
		queues:         map[int]*maxChatQueue{},
		queuedMessages: map[int]bool{},
		log:            cfg.Logger("bridge"),
	}
}

func (b *Bridge) Start() error {
	routes, err := b.db.ChatRoutes(b.accountID)
	if err != nil {
		return fmt.Errorf("failed to load saved routes: %w", err)
	}
	b.sender.AddRoutes(routes)
	b.sender.CheckAutoTopicsChat()

	b.client.OnMessage(b.onMaxMessage)
	b.client.OnEdited(b.onMaxEdited)
	b.client.OnDeleted(b.onMaxDeleted)
	b.client.OnDeletedIDs(b.onMaxDeletedIDs)

	b.client.OnDisconnected(func(reason string) {
		b.log.Warnf("Disconnected: %s", reason)
		b.client.ResetOpenChat()
		b.sendDebug(b.config.Formatter.Disconnected(reason))
	})

	b.client.OnAuthenticationFailure(func(err error) {
		b.log.Errorf("MAX session is no longer valid: %v", err)
		b.sendDebug(b.config.Formatter.SessionExpired(err))
	})

	b.client.OnAuthenticationRestored(func() {
		b.log.Infof("MAX session restored")
		b.sendDebug(b.config.Formatter.SessionRestored())
	})

	b.client.OnAfterReconnect(func() {
		b.log.Infof("Reconnected!")
		b.sendDebug(b.config.Formatter.Reconnected())
		b.saveProfile()
		b.client.EmulateWebClient()
		for _, route := range b.sender.GetRoutes() {
			b.syncChatHistory(route.MaxChatID)
		}
	})

	if err := b.client.Start(); err != nil {
		return fmt.Errorf("failed to start client: %w", err)
	}

	me := b.client.GetMe()
	if me == nil {
		return fmt.Errorf("failed to get client info")
	}
	b.log.Infof("Connected as %s (ID: %d)", me.FirstName, me.ID)
	b.saveProfile()

	b.client.EmulateWebClient()

	for _, route := range b.sender.GetRoutes() {
		targetChat := b.client.GetChat(route.MaxChatID)
		if targetChat == nil {
			b.log.Warnf("Chat %d not found", route.MaxChatID)
			continue
		}

		for userID := range targetChat.Participants {
			b.resolveContact(userID)
		}

		b.syncChatHistory(route.MaxChatID)
	}

	return nil
}

func (b *Bridge) saveProfile() {
	if me := b.client.GetMe(); me != nil {
		if err := b.db.UpdateAccountProfile(b.accountID, me); err != nil {
			b.log.Warnf("Failed to save account profile: %v", err)
		}
	}
}

func (b *Bridge) sendDebug(text string) {
	if b.config.TGDebugUserID == 0 {
		return
	}
	if err := b.sender.SendDebugMessage(text, b.config.TGDebugUserID); err != nil {
		b.log.Warnf("Failed to send debug message: %v", err)
	}
}

func messageText(text string, formatted *string) string {
	if formatted != nil {
		return *formatted
	}
	return text
}

func (b *Bridge) buildOutput(message Message, senderName string, deletionTime *int64, notes []string, chatTitle func() string) richText {
	linked := b.renderOutput(message, senderName, deletionTime, notes, chatTitle, true)
	buttons := linkButtons(message)
	if len(buttons) == 0 {
		return plainText(linked)
	}
	return richText{
		text:    b.renderOutput(message, senderName, deletionTime, notes, chatTitle, false),
		linked:  linked,
		links:   b.config.Formatter.buttonLinks(message),
		buttons: buttons,
	}
}

func (b *Bridge) renderOutput(message Message, senderName string, deletionTime *int64, notes []string, chatTitle func() string, buttonsAsText bool) string {
	f := b.config.Formatter
	timestamp := GetMessageTime(message)
	text := messageText(message.Text, message.FormattedHTMLText)

	if strings.HasPrefix(text, "Добавил") || strings.HasPrefix(text, "Присоединился") || strings.HasPrefix(text, "Создал") {
		return f.Event(NewEventData(f, timestamp, message.ChatID, text, chatTitle))
	}

	data := NewMessageData(f, timestamp, chatTitle)
	data.Sender = EscapeHTML(senderName)
	data.SenderID = message.SenderID
	data.ChatID = message.ChatID
	data.MessageID = message.ID
	text = f.WithAttachments(text, message.Attaches, buttonsAsText)
	data.MessageText = text
	data.Text = text
	data.Notes = notes
	data.Attachments = len(message.Attaches)

	if message.Status == MessageStatusEDITED && message.UpdateTime != nil {
		data.Edited = true
		data.EditTime = f.FormatTime(*message.UpdateTime)
	}

	if deletionTime != nil {
		data.Deleted = true
		data.DeleteTime = f.FormatTime(*deletionTime)
	}

	if linkType, ok := message.Link["type"].(string); ok && linkType == "REPLY" {
		data.Reply = true
	}

	if message.ForwardedMessage != nil {
		fwdSender := ""
		if message.ForwardedMessage.Channel != nil {
			fwdSender = message.ForwardedMessage.Channel.Name
		} else if message.ForwardedMessage.SenderID != nil {
			uid := strconv.Itoa(*message.ForwardedMessage.SenderID)
			fwdSender = b.userNames.GetOrDefault(uid, uid)
		}
		if fwdSender == "" {
			fwdSender = strconv.Itoa(message.ForwardedMessage.ID)
		}
		data.Forwarded = true
		data.ForwardedFrom = EscapeHTML(fwdSender)
		data.ForwardedText = f.WithAttachments(
			messageText(message.ForwardedMessage.Text, message.ForwardedMessage.FormattedHTMLText),
			message.ForwardedMessage.Attaches,
			buttonsAsText,
		)
		data.Text = data.ForwardedText
		data.Attachments += len(message.ForwardedMessage.Attaches)
	}

	return f.Message(data)
}

func controlAttachment(message Message) *Attachment {
	for i := range message.Attaches {
		if message.Attaches[i].Type == AttachmentTypeControl {
			return &message.Attaches[i]
		}
	}
	return nil
}

func (b *Bridge) handleControlMessage(message Message, chatTitle func() string) string {
	controlAttach := controlAttachment(message)
	if controlAttach == nil {
		return ""
	}
	event := controlAttach.Event

	f := b.config.Formatter

	getName := func(uid int) string {
		return EscapeHTML(b.userNames.GetOrDefault(strconv.Itoa(uid), strconv.Itoa(uid)))
	}

	data := EventTextData{}
	if message.SenderID != 0 {
		data.Actor = getName(message.SenderID)
	} else {
		data.Actor = chatTitle()
	}

	switch event {
	case "joinByLink":
		userID := message.SenderID
		if controlAttach.UserID != nil {
			userID = *controlAttach.UserID
		}
		data.User = getName(userID)
		data.Users = data.User
		data.Count = 1

	case "add", "remove":
		userIDs := controlAttach.UserIDs
		if len(userIDs) == 0 && event == "remove" && controlAttach.UserID != nil {
			userIDs = []int{*controlAttach.UserID}
		}
		if len(userIDs) == 0 {
			return ""
		}
		names := make([]string, len(userIDs))
		for i, uid := range userIDs {
			names[i] = getName(uid)
		}
		data.User = names[0]
		data.Users = f.JoinList(names)
		data.Count = len(names)

	case "leave", "new", "title", "icon", "pin":
		data.User = data.Actor
		data.Users = data.Actor
		data.Count = 1
		data.Title = EscapeHTML(controlAttach.Title)

	default:
		if controlAttach.Message == "" {
			return ""
		}
		return f.Event(NewEventData(f, GetMessageTime(message), message.ChatID, EscapeHTML(controlAttach.Message), chatTitle))
	}

	text := f.EventText(event, data)
	return f.Event(NewEventData(f, GetMessageTime(message), message.ChatID, text, chatTitle))
}

func contactName(contact Contact) string {
	name := strings.TrimSpace(contact.FirstName + " " + contact.LastName)
	if name == "" {
		name = strconv.Itoa(contact.ID)
	}
	return name
}

func (b *Bridge) saveContact(contact Contact) string {
	name := contactName(contact)
	b.userNames.Set(strconv.Itoa(contact.ID), name)
	if err := b.db.SaveContact(b.accountID, contact); err != nil {
		b.log.Warnf("Failed to save contact %d: %v", contact.ID, err)
	}
	return name
}

func (b *Bridge) resolveContact(userID int) string {
	key := strconv.Itoa(userID)
	if name, ok := b.userNames.Get(key); ok {
		return name
	}
	contacts, err := b.client.GetContacts([]int{userID})
	if err == nil && len(contacts) > 0 {
		return b.saveContact(contacts[0])
	}
	if name, ok := b.db.ContactName(b.accountID, userID); ok {
		b.userNames.Set(key, name)
		return name
	}
	b.userNames.Set(key, key)
	return key
}

func (b *Bridge) resolveChatTitle(message Message) string {
	if title, ok := b.chatTitles.Get(message.ChatID); ok {
		return title
	}

	title := ""
	chat := b.client.GetChat(message.ChatID)
	if chat == nil {
		if chats, err := b.client.GetChatInfo([]int{message.ChatID}); err == nil && len(chats) > 0 {
			chat = &chats[0]
		}
	}

	if chat != nil {
		if strings.TrimSpace(chat.Title) != "" {
			title = chat.Title
		} else {
			me := b.client.GetMe()
			for userID := range chat.Participants {
				if me == nil || userID != me.ID {
					title = b.resolveContact(userID)
					break
				}
			}
		}
	}

	if title == "" && message.SenderID != 0 {
		title = b.resolveContact(message.SenderID)
	}

	if title == "" {
		if saved, ok := b.db.ChatTitle(b.accountID, message.ChatID); ok {
			title = saved
		}
	}

	if title == "" {
		return fmt.Sprintf("MAX %d", message.ChatID)
	}

	b.chatTitles.Set(message.ChatID, title)
	record := Chat{ID: message.ChatID, Title: title}
	if chat != nil {
		record.Type = chat.Type
	}
	if err := b.db.SaveChat(b.accountID, record); err != nil {
		b.log.Warnf("Failed to save chat %d: %v", message.ChatID, err)
	}
	return title
}

func (b *Bridge) updateChatTitle(message Message) {
	control := controlAttachment(message)
	if control == nil || control.Event != "title" || control.Title == "" {
		return
	}
	b.chatTitles.Set(message.ChatID, control.Title)
	record := Chat{ID: message.ChatID, Title: control.Title}
	if chat := b.client.GetChat(message.ChatID); chat != nil {
		record.Type = chat.Type
	}
	if err := b.db.SaveChat(b.accountID, record); err != nil {
		b.log.Warnf("Failed to save chat %d: %v", message.ChatID, err)
	}
}

func (b *Bridge) chatTitleResolver(message Message) func() string {
	return func() string {
		return EscapeHTML(b.resolveChatTitle(message))
	}
}

type mediaSet struct {
	audios         []*MediaFile
	audioDurations []int
	audioFiles     []*MediaFile
	files          []*MediaFile
	images         []*MediaFile
	videos         []*MediaFile
	cards          []Attachment
	stickers       [][]*MediaFile
	videoNotes     []*MediaFile
	notes          []string
}

func (m *mediaSet) add(cfg *Config, list *[]*MediaFile, media *MediaFile) bool {
	if media == nil {
		return false
	}
	if media.TooLarge {
		m.notes = append(m.notes, cfg.Formatter.FileTooLarge(media.Size))
		return false
	}
	*list = append(*list, media)
	return true
}

func (b *Bridge) mediaLink(kind string, id int, request func() (string, error)) (string, error) {
	var err error
	for attempt := 0; attempt < b.config.MediaDownloadMaxRetries; attempt++ {
		if attempt > 0 {
			delay := b.config.MediaDownloadRetryDelay * time.Duration(1<<uint(attempt-1))
			b.log.Warnf("Retrying link request of %s %d (attempt %d/%d) after %v: %v", kind, id, attempt+1, b.config.MediaDownloadMaxRetries, delay, err)
			time.Sleep(delay)
		}
		var link string
		if link, err = request(); err == nil {
			return link, nil
		}
	}
	b.log.Errorf("Failed to get link of %s %d: %v", kind, id, err)
	return "", err
}

func (b *Bridge) collectAttachments(message Message, attaches []Attachment, media *mediaSet) {
	cfg := b.config
	for _, attach := range attaches {
		if cfg.AttachmentsWithoutCaption == AttachmentsOnlyNote && withoutCaption(attach) {
			continue
		}
		switch attach.Type {
		case AttachmentTypeAudio:
			if attach.AudioURL != "" {
				file := DownloadAudio(cfg, attach.AudioURL, attach.AudioID)
				if media.add(cfg, &media.audios, file) {
					dur := 0
					if attach.AudioDuration != nil {
						dur = *attach.AudioDuration
					}
					media.audioDurations = append(media.audioDurations, dur)
				}
			}
		case AttachmentTypeFile:
			url, err := b.mediaLink("file", attach.FileID, func() (string, error) {
				return b.client.GetFileLink(attach, message)
			})
			if err == nil {
				file := DownloadFile(cfg, url, attach.FileID, attach.FileName, attach.FileSize)
				if IsAudioFile(attach.FileName) {
					media.add(cfg, &media.audioFiles, file)
				} else {
					media.add(cfg, &media.files, file)
				}
			}
		case AttachmentTypePhoto:
			if isWebLink(attach.MP4URL) && media.add(cfg, &media.videos, DownloadGIF(cfg, attach.MP4URL, attach.PhotoID)) {
				continue
			}
			if attach.BaseURL != "" && attach.PhotoToken != "" {
				media.add(cfg, &media.images, DownloadPhoto(cfg, attach.BaseURL, attach.PhotoToken, attach.PhotoID))
			}
		case AttachmentTypeSticker:
			var sticker []*MediaFile
			if isWebLink(attach.AnimationURL) {
				media.add(cfg, &sticker, DownloadAnimatedSticker(cfg, attach.AnimationURL, attach.StickerID))
			}
			if isWebLink(attach.URL) {
				media.add(cfg, &sticker, DownloadSticker(cfg, attach.URL, attach.StickerID))
			}
			if len(sticker) > 0 {
				media.stickers = append(media.stickers, sticker)
			} else {
				media.notes = append(media.notes, cfg.Formatter.Sticker())
			}
		case AttachmentTypeLocation, AttachmentTypePoll:
			media.cards = append(media.cards, attach)
		case AttachmentTypeContact:
			if attach.Phone != "" {
				media.cards = append(media.cards, attach)
			}
		case AttachmentTypeVideo:
			url, err := b.mediaLink("video", attach.VideoID, func() (string, error) {
				return b.client.GetVideoLink(attach, message)
			})
			if err == nil {
				target := &media.videos
				if withoutCaption(attach) {
					target = &media.videoNotes
				}
				media.add(cfg, target, DownloadVideo(cfg, url, attach.VideoID))
			}
		}
	}
}

func (b *Bridge) telegramChatID(stored *StoredMessage, maxChatID int) int64 {
	if stored.TelegramChatID != 0 {
		return stored.TelegramChatID
	}
	if route := b.sender.FindRoute(maxChatID); route != nil {
		return route.TelegramChatID
	}
	return 0
}

func (b *Bridge) replyTarget(message Message, route *ChatRoute) *int {
	if message.Link == nil {
		return nil
	}
	if linkType, ok := message.Link["type"].(string); !ok || linkType != "REPLY" {
		return nil
	}
	replyMsg, ok := message.Link["message"].(map[string]interface{})
	if !ok {
		return nil
	}
	rid := ParseID(replyMsg["id"])
	if rid == 0 {
		return nil
	}
	stored, _ := b.db.MessageByMaxID(b.accountID, int64(rid))
	if stored == nil {
		return nil
	}
	if stored.TelegramChatID != 0 && stored.TelegramChatID != route.TelegramChatID {
		return nil
	}
	tgID := stored.TelegramMessageID()
	if tgID == 0 {
		return nil
	}
	return &tgID
}

func (b *Bridge) saveMessage(message Message, route *ChatRoute, primary int, parts, continuations []int) {
	ids := []int64{}
	if primary != 0 {
		ids = append(ids, int64(primary))
	}
	for _, id := range parts {
		if id != 0 && id != primary {
			ids = append(ids, int64(id))
		}
	}

	rest := make([]int64, len(continuations))
	for i, id := range continuations {
		rest[i] = int64(id)
	}

	stored := &StoredMessage{
		AccountID:          b.accountID,
		MaxChatID:          int64(message.ChatID),
		MaxMessageID:       int64(message.ID),
		MaxSenderID:        int64(message.SenderID),
		Direction:          DirectionMaxToTelegram,
		TelegramChatID:     route.TelegramChatID,
		TelegramMessageIDs: ids,
		Continuations:      rest,
		SentAt:             GetMessageTime(message),
	}
	if err := b.db.SaveMessage(stored); err != nil {
		b.log.Errorf("Failed to save message %d to database: %v", message.ID, err)
	}
}

type preparedMessage struct {
	exists  bool
	control bool
	output  richText
	media   *mediaSet
}

type sendStepKind string

const (
	sendStepGroup        sendStepKind = "media group"
	sendStepAudio        sendStepKind = "audio"
	sendStepVoice        sendStepKind = "voice"
	sendStepText         sendStepKind = "text"
	sendStepContinuation sendStepKind = "next part"
	sendStepCard         sendStepKind = "card"
	sendStepSticker      sendStepKind = "sticker"
	sendStepVideoNote    sendStepKind = "video message"
)

type sendStep struct {
	kind     sendStepKind
	files    []*MediaFile
	card     Attachment
	duration int
	content  richText
	reply    *int
	hasText  bool
}

func (b *Bridge) collectMedia(message Message) *mediaSet {
	media := &mediaSet{}
	b.collectAttachments(message, message.Attaches, media)
	if message.ForwardedMessage != nil {
		b.collectAttachments(message, message.ForwardedMessage.Attaches, media)
	}
	return media
}

func (b *Bridge) prepareMessage(message Message) *preparedMessage {
	if existing, _ := b.db.MessageByMaxID(b.accountID, int64(message.ID)); existing != nil {
		return &preparedMessage{exists: true}
	}

	b.log.Debugf("Preparing message %d from chat %d (sender %d)", message.ID, message.ChatID, message.SenderID)
	b.resolveContact(message.SenderID)

	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		b.resolveContact(*message.ForwardedMessage.SenderID)
	}

	if message.ForwardedMessage != nil && message.ForwardedMessage.Channel != nil && message.ForwardedMessage.Channel.ID != 0 {
		channelID := message.ForwardedMessage.Channel.ID
		if _, ok := b.channelNames.Get(channelID); !ok {
			if message.ForwardedMessage.Channel.Name != "" {
				b.channelNames.Set(channelID, message.ForwardedMessage.Channel.Name)
			} else if channelID < 0 {
				if chats, err := b.client.GetChatInfo([]int{channelID}); err == nil && len(chats) > 0 {
					b.channelNames.Set(channelID, chats[0].Title)
				}
			}
		}
	}

	var controlUserIDs []int
	for _, attach := range message.Attaches {
		if attach.Type == AttachmentTypeControl {
			controlUserIDs = append(controlUserIDs, message.SenderID)
			switch attach.Event {
			case "add", "remove":
				controlUserIDs = append(controlUserIDs, attach.UserIDs...)
			case "joinByLink":
				if attach.UserID != nil {
					controlUserIDs = append(controlUserIDs, *attach.UserID)
				}
			}
			break
		}
	}

	if len(controlUserIDs) > 0 {
		uniqueUserIDs := make(map[int]struct{})
		for _, uid := range controlUserIDs {
			uniqueUserIDs[uid] = struct{}{}
		}
		idsToFetch := make([]int, 0, len(uniqueUserIDs))
		for uid := range uniqueUserIDs {
			if _, ok := b.userNames.Get(strconv.Itoa(uid)); !ok {
				idsToFetch = append(idsToFetch, uid)
			}
		}
		if len(idsToFetch) > 0 {
			contacts, err := b.client.GetContacts(idsToFetch)
			if err == nil {
				for _, contact := range contacts {
					b.saveContact(contact)
				}
			} else {
				b.log.Warnf("Failed to fetch contacts for control message: %v", err)
			}
		}
	}

	chatTitle := b.chatTitleResolver(message)

	if controlOutput := b.handleControlMessage(message, chatTitle); controlOutput != "" {
		return &preparedMessage{control: true, output: plainText(controlOutput)}
	}
	if control := controlAttachment(message); control != nil && message.Text == "" {
		b.log.Debugf("System event %q of message %d is not forwarded", control.Event, message.ID)
		return &preparedMessage{exists: true}
	}

	media := b.collectMedia(message)
	senderName := b.userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))
	content := &preparedMessage{
		output: b.buildOutput(message, senderName, nil, media.notes, chatTitle),
		media:  media,
	}
	return content
}

func (b *Bridge) messageRoute(message Message) *ChatRoute {
	if route := b.sender.FindRoute(message.ChatID); route != nil {
		return route
	}
	if b.config.AutoTopicsChatID == 0 {
		return nil
	}

	title := b.resolveChatTitle(message)
	b.log.Infof("No route for MAX chat %d (%s), creating a new topic", message.ChatID, title)
	created, err := b.sender.CreateAutoRoute(message.ChatID, title)
	if err != nil {
		b.log.Errorf("Failed to create topic for MAX chat %d: %v", message.ChatID, err)
		return nil
	}
	if err := b.db.SaveChatRoute(b.accountID, *created, title); err != nil {
		b.log.Errorf("Failed to save route for MAX chat %d: %v", message.ChatID, err)
	} else {
		b.log.Infof("Route for MAX chat %d saved to database", message.ChatID)
	}
	return created
}

func (b *Bridge) deliverMessage(message Message, content *preparedMessage) {
	if content.exists {
		return
	}

	route := b.messageRoute(message)
	if route == nil {
		return
	}

	if existing, _ := b.db.MessageByMaxID(b.accountID, int64(message.ID)); existing != nil {
		return
	}

	if content.control {
		tgMsgID, err := b.sender.SendMessage(content.output.text, message.ChatID, nil)
		if err != nil {
			b.log.Errorf("Failed to send control message %d to Telegram: %v", message.ID, err)
			return
		}
		b.saveMessage(message, route, tgMsgID, nil, nil)
		b.updateChatTitle(message)
		b.log.Infof("Control message %d saved with TG ID %d", message.ID, tgMsgID)
		b.client.MarkAsRead(message)
		return
	}

	tgMsgID, parts, continuations := b.sendContent(message, content, b.replyTarget(message, route))
	if tgMsgID == 0 && len(parts) == 0 {
		b.log.Errorf("Message %d was not sent to Telegram", message.ID)
		return
	}

	b.saveMessage(message, route, tgMsgID, parts, continuations)
	b.log.Infof("Message %d sent to Telegram with TG ID %d", message.ID, tgMsgID)
	b.client.MarkAsRead(message)
}

func (b *Bridge) withoutSender(message Message) bool {
	return b.config.AttachmentsWithoutCaption == AttachmentsOnlyAttachment && onlyWithoutCaption(message)
}

func (b *Bridge) textSteps(step sendStep, output richText) []sendStep {
	parts := b.splitOutput(output, textLimit(step.kind != sendStepText))
	step.content, step.hasText = parts[0], true
	steps := []sendStep{step}
	for _, part := range parts[1:] {
		steps = append(steps, sendStep{kind: sendStepContinuation, content: part})
	}
	return steps
}

func (b *Bridge) sendSteps(message Message, media *mediaSet, output richText, reply *int) []sendStep {
	var steps []sendStep
	visual := append(append(append([]*MediaFile{}, media.images...), media.videos...), media.files...)
	hasVisual := len(visual) > 0
	hasAudioFiles := len(media.audioFiles) > 0
	textPlaced := len(media.audios)+len(media.videoNotes) > 0 || hasVisual == hasAudioFiles

	separate := len(media.audios) + len(media.videoNotes) + len(media.stickers) + len(media.cards)
	skipText := separate > 0 && len(media.notes) == 0 && b.withoutSender(message)
	if textPlaced && !skipText {
		steps = append(steps, b.textSteps(sendStep{kind: sendStepText, reply: reply}, output)...)
		reply = nil
	}

	for _, batch := range b.sender.MediaBatches(visual) {
		step := sendStep{kind: sendStepGroup, files: batch, reply: reply}
		if !textPlaced {
			steps = append(steps, b.textSteps(step, output)...)
			textPlaced = true
			continue
		}
		steps = append(steps, step)
	}

	for _, file := range media.audioFiles {
		step := sendStep{kind: sendStepAudio, files: []*MediaFile{file}, reply: reply}
		if !textPlaced {
			steps = append(steps, b.textSteps(step, output)...)
			textPlaced = true
			continue
		}
		steps = append(steps, step)
	}

	for i, file := range media.audios {
		duration := 0
		if i < len(media.audioDurations) {
			duration = media.audioDurations[i]
		}
		steps = append(steps, sendStep{kind: sendStepVoice, files: []*MediaFile{file}, duration: duration, reply: reply})
	}
	for _, file := range media.videoNotes {
		steps = append(steps, sendStep{kind: sendStepVideoNote, files: []*MediaFile{file}, reply: reply})
	}
	for _, sticker := range media.stickers {
		steps = append(steps, sendStep{kind: sendStepSticker, files: sticker, reply: reply})
	}
	for _, card := range media.cards {
		steps = append(steps, sendStep{kind: sendStepCard, card: card, reply: reply})
	}
	return steps
}

func sameSteps(a, b []sendStep) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].kind != b[i].kind || len(a[i].files) != len(b[i].files) || a[i].hasText != b[i].hasText {
			return false
		}
	}
	return true
}

func (b *Bridge) sendStep(chatID int, step sendStep) ([]int, error) {
	var id int
	var err error
	switch step.kind {
	case sendStepGroup:
		if len(step.files) > 1 || len(step.content.buttons) == 0 {
			return b.sender.SendMediaGroup(step.files, step.content.linked, chatID, step.reply)
		}
		id, err = b.sender.SendSingleMedia(b.sender.getMediaType(step.files[0]), step.files[0], step.content, chatID, step.reply)
	case sendStepAudio:
		id, err = b.sender.SendSingleMedia("audio", step.files[0], step.content, chatID, step.reply)
	case sendStepVoice:
		id, err = b.sender.SendVoice(step.files[0], chatID, step.reply, step.duration)
	case sendStepSticker:
		id, err = b.sender.SendSticker(step.files, chatID, step.reply)
	case sendStepVideoNote:
		id, err = b.sender.SendVideoNote(step.files[0], chatID, step.reply)
	case sendStepCard:
		switch step.card.Type {
		case AttachmentTypeLocation:
			id, err = b.sender.SendLocation(step.card, chatID, step.reply)
		case AttachmentTypePoll:
			id, err = b.sender.SendPoll(step.card, chatID, step.reply)
		default:
			id, err = b.sender.SendContact(step.card, chatID, step.reply)
		}
	default:
		id, err = b.sender.SendRichMessage(step.content, chatID, step.reply)
	}
	if err != nil {
		return nil, err
	}
	return []int{id}, nil
}

func (b *Bridge) sendContent(message Message, content *preparedMessage, reply *int) (int, []int, []int) {
	steps := b.sendSteps(message, content.media, content.output, reply)
	b.log.Debugf("Sending message %d to Telegram in %d part(s)", message.ID, len(steps))

	var tgMsgID int
	var parts, continuations []int
	refreshed := false
	textSent := false
	textFailed := false

	for i := range steps {
		if steps[i].kind == sendStepContinuation && !textSent {
			continue
		}
		ids, err := b.sendStep(message.ChatID, steps[i])
		if err != nil && IsMediaReadError(err) && !refreshed {
			refreshed = true
			b.log.Warnf("Failed to read media of message %d, requesting it from MAX again: %v", message.ID, err)
			if fresh := b.sendSteps(message, b.collectMedia(message), content.output, reply); sameSteps(steps, fresh) {
				steps = fresh
				ids, err = b.sendStep(message.ChatID, steps[i])
			}
		}
		if err != nil {
			b.log.Errorf("Failed to send %s of message %d to Telegram: %v", steps[i].kind, message.ID, err)
			if steps[i].kind == sendStepText {
				textFailed = true
			}
			continue
		}
		if steps[i].hasText {
			textSent = true
		}
		if tgMsgID == 0 && steps[i].hasText && len(ids) > 0 {
			tgMsgID = ids[0]
		}
		if steps[i].kind == sendStepContinuation {
			continuations = append(continuations, ids...)
			continue
		}
		parts = append(parts, ids...)
	}

	if !textSent && !textFailed && (len(parts) == 0 || !b.withoutSender(message)) {
		b.log.Warnf("Sending the text of message %d to Telegram without its media", message.ID)
		for i, step := range b.textSteps(sendStep{kind: sendStepText, reply: reply}, content.output) {
			ids, err := b.sendStep(message.ChatID, step)
			if err != nil {
				b.log.Errorf("Failed to send text of message %d to Telegram: %v", message.ID, err)
				break
			}
			if i > 0 {
				continuations = append(continuations, ids...)
				continue
			}
			if tgMsgID == 0 {
				tgMsgID = ids[0]
			}
			parts = append(parts, ids...)
		}
	}

	return tgMsgID, parts, continuations
}

func hasAttachments(message Message) bool {
	if len(message.Attaches) > 0 {
		return true
	}
	return message.ForwardedMessage != nil && len(message.ForwardedMessage.Attaches) > 0
}

func (b *Bridge) splitOutput(output richText, firstLimit int) []richText {
	if !b.config.SplitLongMessages {
		return []richText{output}
	}
	return output.split(firstLimit)
}

func (b *Bridge) editOutput(chatID int64, stored *StoredMessage, output richText, message Message) error {
	tgMsgID := stored.TelegramMessageID()
	if hasAttachments(message) {
		parts := b.splitOutput(output, telegramCaptionLimit)
		if err := b.sender.EditMessageCaption(chatID, tgMsgID, parts[0]); err == nil {
			b.updateContinuations(chatID, stored, parts[1:], message)
			return nil
		}
	}
	parts := b.splitOutput(output, telegramTextLimit)
	if err := b.sender.EditMessageText(chatID, tgMsgID, parts[0]); err != nil {
		return err
	}
	b.updateContinuations(chatID, stored, parts[1:], message)
	return nil
}

func (b *Bridge) updateContinuations(chatID int64, stored *StoredMessage, parts []richText, message Message) {
	if len(parts) == 0 && len(stored.Continuations) == 0 {
		return
	}

	previous := stored.Continuations
	stored.Continuations = nil
	for i, part := range parts {
		if i < len(previous) {
			if err := b.sender.EditMessageText(chatID, int(previous[i]), part); err != nil {
				b.log.Errorf("Failed to edit part %d of message %d in Telegram: %v", i+2, message.ID, err)
			}
			stored.Continuations = append(stored.Continuations, previous[i])
			continue
		}
		if route := b.sender.FindRoute(message.ChatID); route == nil || route.TelegramChatID != chatID {
			b.log.Warnf("The chat of message %d has another route now, the rest of its text was not sent", message.ID)
			break
		}
		replyTo := stored.TelegramMessageID()
		id, err := b.sender.SendRichMessage(part, message.ChatID, &replyTo)
		if err != nil {
			b.log.Errorf("Failed to send part %d of message %d to Telegram: %v", i+2, message.ID, err)
			break
		}
		stored.Continuations = append(stored.Continuations, int64(id))
	}
	for i := len(parts); i < len(previous); i++ {
		if err := b.sender.DeleteMessage(chatID, int(previous[i])); err != nil {
			b.log.Errorf("Failed to delete part %d of message %d in Telegram: %v", i+2, message.ID, err)
			stored.Continuations = append(stored.Continuations, previous[i])
		}
	}
	if err := b.db.SaveMessage(stored); err != nil {
		b.log.Errorf("Failed to save parts of message %d to database: %v", message.ID, err)
	}
}

func (b *Bridge) handleEditedMessage(message Message) {
	if b.sender.FindRoute(message.ChatID) == nil {
		return
	}

	stored, err := b.db.MessageByMaxID(b.accountID, int64(message.ID))
	if err != nil || stored == nil {
		b.log.Debugf("Edited message %d not found in database", message.ID)
		return
	}

	if stored.Direction == DirectionTelegramToMax {
		b.log.Debugf("Edited message %d was sent from Telegram, skipping", message.ID)
		return
	}

	if b.withoutSender(message) {
		b.log.Debugf("Edited message %d has no text in Telegram, skipping", message.ID)
		if message.UpdateTime != nil {
			b.db.MarkMessageEdited(stored.ID, *message.UpdateTime)
		}
		return
	}

	tgMsgID := stored.TelegramMessageID()
	chatID := b.telegramChatID(stored, message.ChatID)
	if tgMsgID == 0 || chatID == 0 {
		b.log.Warnf("Edited message %d has no Telegram message in database, skipping", message.ID)
		return
	}

	b.resolveContact(message.SenderID)
	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		b.resolveContact(*message.ForwardedMessage.SenderID)
	}

	senderName := b.userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))
	output := b.buildOutput(message, senderName, nil, nil, b.chatTitleResolver(message))

	if err := b.editOutput(chatID, stored, output, message); err != nil {
		b.log.Errorf("Failed to edit message %d in Telegram: %v", message.ID, err)
		return
	}

	b.log.Infof("Message %d edited in Telegram", message.ID)
	editTime := GetMessageTime(message)
	if message.UpdateTime != nil {
		editTime = *message.UpdateTime
	}
	if editTime > 0 {
		b.db.MarkMessageEdited(stored.ID, editTime)
	}
}

func (b *Bridge) deleteTelegramMessages(chatID int64, stored *StoredMessage) {
	for _, id := range append(append([]int64{}, stored.TelegramMessageIDs...), stored.Continuations...) {
		if err := b.sender.DeleteMessage(chatID, int(id)); err != nil {
			b.log.Errorf("Failed to delete message %d (TG ID %d) in Telegram: %v", stored.MaxMessageID, id, err)
		}
	}
	b.db.DeleteMessage(stored.ID)
}

func (b *Bridge) handleDeletedMessage(message Message) {
	if b.sender.FindRoute(message.ChatID) == nil {
		return
	}

	stored, err := b.db.MessageByMaxID(b.accountID, int64(message.ID))
	if err != nil || stored == nil {
		b.log.Debugf("Deleted message %d not found in database", message.ID)
		return
	}

	tgMsgID := stored.TelegramMessageID()
	chatID := b.telegramChatID(stored, message.ChatID)
	if tgMsgID == 0 || chatID == 0 {
		b.log.Warnf("Deleted message %d has no Telegram message in database, skipping", message.ID)
		return
	}

	if stored.DeletedAt != 0 {
		return
	}

	if stored.Direction == DirectionTelegramToMax {
		if b.config.SaveDeleted {
			b.db.MarkMessageDeleted(stored.ID, time.Now().Unix())
			b.log.Infof("Message %d sent from Telegram was deleted in MAX", message.ID)
			return
		}
		b.deleteTelegramMessages(chatID, stored)
		b.log.Infof("Message %d sent from Telegram was deleted in MAX and Telegram", message.ID)
		return
	}

	if !b.config.SaveDeleted {
		b.deleteTelegramMessages(chatID, stored)
		b.log.Infof("Message %d deleted from Telegram and database", message.ID)
		return
	}

	deletionTimestamp := time.Now().UnixMilli()
	if message.UpdateTime != nil {
		deletionTimestamp = *message.UpdateTime
	}

	if message.Time == nil || b.withoutSender(message) {
		if _, err := b.sender.SendMessage(b.config.Formatter.DeletedMessage(deletionTimestamp), message.ChatID, &tgMsgID); err != nil {
			b.log.Errorf("Failed to report deleted message %d in Telegram: %v", message.ID, err)
			return
		}
		b.db.MarkMessageDeleted(stored.ID, deletionTimestamp)
		b.log.Infof("Message %d marked as deleted (reply with marker)", message.ID)
		return
	}

	b.resolveContact(message.SenderID)
	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		b.resolveContact(*message.ForwardedMessage.SenderID)
	}

	senderName := b.userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))

	output := b.buildOutput(message, senderName, &deletionTimestamp, nil, b.chatTitleResolver(message))

	if err := b.editOutput(chatID, stored, output, message); err != nil {
		b.log.Errorf("Failed to edit deleted message %d in Telegram: %v", message.ID, err)
		return
	}
	b.db.MarkMessageDeleted(stored.ID, deletionTimestamp)
	b.log.Infof("Message %d marked as deleted (edited with marker)", message.ID)
}

func (b *Bridge) syncChatHistory(chatID int) {
	b.log.Infof("Starting chat history synchronization for chat %d...", chatID)

	b.client.OpenChat(chatID)
	messages, err := b.client.GetMessages(chatID, b.config.SyncHistoryDepth, 0, nil)
	if err != nil {
		b.log.Errorf("Failed to get chat history: %v", err)
		return
	}

	sort.Slice(messages, func(i, j int) bool {
		return messageBefore(messages[i], messages[j])
	})

	for _, msg := range messages {
		if msg.Status == MessageStatusREMOVED {
			continue
		}
		b.recent.Add(msg)

		stored, _ := b.db.MessageByMaxID(b.accountID, int64(msg.ID))
		if stored == nil {
			b.log.Infof("Found historical message %d, sending to Telegram", msg.ID)
			b.enqueueMax(maxEventNew, msg)
			continue
		}

		if msg.Status == MessageStatusEDITED {
			updateTime := GetMessageTime(msg)
			if msg.UpdateTime != nil {
				updateTime = *msg.UpdateTime
			}
			if updateTime > stored.EditedAt {
				b.log.Infof("Message %d was edited, updating in Telegram", msg.ID)
				b.enqueueMax(maxEventEdited, msg)
			}
		}
	}

	b.log.Infof("Chat history synchronization completed.")
}
