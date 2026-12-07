package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/mochensky/max2tg/src"
)

func safeInt64(m map[string]interface{}, key string) int64 {
	if v, ok := m[key]; ok {
		if i, ok := v.(int64); ok {
			return i
		}
	}
	return 0
}

func messageText(text string, formatted *string) string {
	if formatted != nil {
		return *formatted
	}
	return text
}

func BuildOutput(cfg *src.Config, message src.Message, senderName string, userNames *src.SafeMap, deletionTime *int64, notes []string, chatTitle func() string) string {
	f := cfg.Formatter
	timestamp := src.GetMessageTime(message)
	text := messageText(message.Text, message.FormattedHTMLText)

	if strings.HasPrefix(text, "Добавил") || strings.HasPrefix(text, "Присоединился") || strings.HasPrefix(text, "Создал") {
		return f.Event(src.NewEventData(f, timestamp, message.ChatID, text, chatTitle))
	}

	data := src.NewMessageData(f, timestamp, chatTitle)
	data.Sender = src.EscapeHTML(senderName)
	data.SenderID = message.SenderID
	data.ChatID = message.ChatID
	data.MessageID = message.ID
	data.MessageText = text
	data.Text = text
	data.Notes = notes
	data.Attachments = len(message.Attaches)

	if message.Status == src.MessageStatusEDITED && message.UpdateTime != nil {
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
			fwdSender = userNames.GetOrDefault(uid, uid)
		}
		if fwdSender == "" {
			fwdSender = strconv.Itoa(message.ForwardedMessage.ID)
		}
		data.Forwarded = true
		data.ForwardedFrom = src.EscapeHTML(fwdSender)
		data.ForwardedText = messageText(message.ForwardedMessage.Text, message.ForwardedMessage.FormattedHTMLText)
		data.Text = data.ForwardedText
		data.Attachments += len(message.ForwardedMessage.Attaches)
	}

	return f.Message(data)
}

func HandleControlMessage(cfg *src.Config, message src.Message, userNames *src.SafeMap, chatTitle func() string) string {
	if len(message.Attaches) == 0 {
		return ""
	}

	var controlAttach *src.Attachment
	for i := range message.Attaches {
		attach := message.Attaches[i]
		if attach.Type == src.AttachmentTypeControl {
			controlAttach = &attach
			break
		}
	}
	if controlAttach == nil {
		return ""
	}

	event := controlAttach.Event
	if event == "" || (event != "add" && event != "joinByLink" && event != "remove" && event != "leave" && event != "new") {
		return ""
	}

	f := cfg.Formatter

	getName := func(uid int) string {
		return src.EscapeHTML(userNames.GetOrDefault(strconv.Itoa(uid), strconv.Itoa(uid)))
	}

	data := src.EventTextData{Actor: getName(message.SenderID)}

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

	case "leave", "new":
		data.User = data.Actor
		data.Users = data.Actor
		data.Count = 1
	}

	text := f.EventText(event, data)
	return f.Event(src.NewEventData(f, src.GetMessageTime(message), message.ChatID, text, chatTitle))
}

var (
	appLog    = src.NewLogger("app")
	bridgeLog = src.NewLogger("bridge")
)

var processingMessages sync.Map

var chatTitles = src.NewSafeIntMap()

func resolveContact(client *src.Client, userNames *src.SafeMap, userID int) string {
	key := strconv.Itoa(userID)
	if name, ok := userNames.Get(key); ok {
		return name
	}
	contacts, err := client.GetContacts([]int{userID})
	if err == nil && len(contacts) > 0 {
		contact := contacts[0]
		name := strings.TrimSpace(contact.FirstName + " " + contact.LastName)
		if name == "" {
			name = key
		}
		userNames.Set(key, name)
		return name
	}
	userNames.Set(key, key)
	return key
}

func resolveChatTitle(client *src.Client, userNames *src.SafeMap, message src.Message) string {
	if title, ok := chatTitles.Get(message.ChatID); ok {
		return title
	}

	title := ""
	chat := client.GetChat(message.ChatID)
	if chat == nil {
		if chats, err := client.GetChatInfo([]int{message.ChatID}); err == nil && len(chats) > 0 {
			chat = &chats[0]
		}
	}

	if chat != nil {
		if strings.TrimSpace(chat.Title) != "" {
			title = chat.Title
		} else {
			me := client.GetMe()
			for userID := range chat.Participants {
				if me == nil || userID != me.ID {
					title = resolveContact(client, userNames, userID)
					break
				}
			}
		}
	}

	if title == "" && message.SenderID != 0 {
		title = resolveContact(client, userNames, message.SenderID)
	}

	if title == "" {
		return fmt.Sprintf("MAX %d", message.ChatID)
	}

	chatTitles.Set(message.ChatID, title)
	return title
}

func chatTitleResolver(client *src.Client, userNames *src.SafeMap, message src.Message) func() string {
	return func() string {
		return src.EscapeHTML(resolveChatTitle(client, userNames, message))
	}
}

func collectAttachments(client *src.Client, cfg *src.Config, message src.Message, attaches []src.Attachment, media *mediaSet) {
	for _, attach := range attaches {
		switch attach.Type {
		case src.AttachmentTypeAudio:
			if attach.AudioURL != "" {
				file := src.DownloadAudio(cfg, attach.AudioURL, attach.AudioID)
				if media.add(cfg, &media.audios, file) {
					dur := 0
					if attach.AudioDuration != nil {
						dur = *attach.AudioDuration
					}
					media.audioDurations = append(media.audioDurations, dur)
				}
			}
		case src.AttachmentTypeFile:
			url, err := client.GetFileLink(attach, message)
			if err == nil {
				file := src.DownloadFile(cfg, url, attach.FileID, attach.FileName, attach.FileSize)
				if src.IsAudioFile(attach.FileName) {
					media.add(cfg, &media.audioFiles, file)
				} else {
					media.add(cfg, &media.files, file)
				}
			}
		case src.AttachmentTypePhoto:
			if attach.BaseURL != "" && attach.PhotoToken != "" {
				media.add(cfg, &media.images, src.DownloadPhoto(cfg, attach.BaseURL, attach.PhotoToken, attach.PhotoID))
			}
		case src.AttachmentTypeVideo:
			url, err := client.GetVideoLink(attach, message)
			if err == nil {
				media.add(cfg, &media.videos, src.DownloadVideo(cfg, url, attach.VideoID))
			}
		}
	}
}

type mediaSet struct {
	audios         []*src.MediaFile
	audioDurations []int
	audioFiles     []*src.MediaFile
	files          []*src.MediaFile
	images         []*src.MediaFile
	videos         []*src.MediaFile
	notes          []string
}

func (m *mediaSet) add(cfg *src.Config, list *[]*src.MediaFile, media *src.MediaFile) bool {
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

func ProcessMessage(client *src.Client, db *src.Database, sender *src.TelegramSender, message src.Message, userNames *src.SafeMap, channelNames *src.SafeIntMap, cfg *src.Config) {
	defer func() {
		if r := recover(); r != nil {
			bridgeLog.Errorf("PANIC in ProcessMessage (msgID=%d, chatID=%d): %v", message.ID, message.ChatID, r)
		}
	}()

	route := sender.FindRoute(message.ChatID)
	if route == nil {
		if cfg.AutoTopicsChatID == 0 {
			return
		}
		title := resolveChatTitle(client, userNames, message)
		bridgeLog.Infof("No route for MAX chat %d (%s), creating a new topic", message.ChatID, title)
		if _, err := sender.CreateAutoRoute(message.ChatID, title); err != nil {
			bridgeLog.Errorf("Failed to create topic for MAX chat %d: %v", message.ChatID, err)
			return
		}
	}

	if _, busy := processingMessages.LoadOrStore(message.ID, struct{}{}); busy {
		bridgeLog.Debugf("Message %d is already being processed, skipping duplicate", message.ID)
		return
	}
	defer processingMessages.Delete(message.ID)

	bridgeLog.Debugf("Processing message %d from chat %d (sender %d)", message.ID, message.ChatID, message.SenderID)

	existing, _ := db.GetMessageByMaxID(int64(message.ID))
	if existing != nil {
		return
	}

	bridgeLog.Debugf("Resolving sender contact for message %d", message.ID)
	resolveContact(client, userNames, message.SenderID)

	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		resolveContact(client, userNames, *message.ForwardedMessage.SenderID)
	}

	if message.ForwardedMessage != nil && message.ForwardedMessage.Channel != nil && message.ForwardedMessage.Channel.ID != 0 {
		channelID := message.ForwardedMessage.Channel.ID
		if _, ok := channelNames.Get(channelID); !ok {
			if message.ForwardedMessage.Channel.Name != "" {
				channelNames.Set(channelID, message.ForwardedMessage.Channel.Name)
			} else if channelID < 0 {
				if chats, err := client.GetChatInfo([]int{channelID}); err == nil && len(chats) > 0 {
					channelNames.Set(channelID, chats[0].Title)
				}
			}
		}
	}

	var controlUserIDs []int
	for _, attach := range message.Attaches {
		if attach.Type == src.AttachmentTypeControl {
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
			if _, ok := userNames.Get(strconv.Itoa(uid)); !ok {
				idsToFetch = append(idsToFetch, uid)
			}
		}
		if len(idsToFetch) > 0 {
			contacts, err := client.GetContacts(idsToFetch)
			if err == nil {
				for _, contact := range contacts {
					key := strconv.Itoa(contact.ID)
					fullName := strings.TrimSpace(contact.FirstName + " " + contact.LastName)
					if fullName == "" {
						fullName = key
					}
					userNames.Set(key, fullName)
				}
			} else {
				bridgeLog.Warnf("Failed to fetch contacts for control message: %v", err)
			}
		}
	}

	chatTitle := chatTitleResolver(client, userNames, message)

	if controlOutput := HandleControlMessage(cfg, message, userNames, chatTitle); controlOutput != "" {
		tgMsgID, err := sender.SendMessage(controlOutput, message.ChatID, nil)
		if err != nil {
			bridgeLog.Errorf("Failed to send control message to Telegram: %v", err)
			return
		}
		ts := src.GetMessageTime(message)
		db.AddMessage(int64(message.ID), int64(tgMsgID), int64(message.SenderID), ts, 0)
		bridgeLog.Infof("Control message %d saved with TG ID %d", message.ID, tgMsgID)
		client.MarkAsRead(message)
		return
	}

	media := &mediaSet{}
	collectAttachments(client, cfg, message, message.Attaches, media)
	if message.ForwardedMessage != nil {
		collectAttachments(client, cfg, message, message.ForwardedMessage.Attaches, media)
	}
	audios, audioDurations, audioFiles := media.audios, media.audioDurations, media.audioFiles
	files, images, videos := media.files, media.images, media.videos

	senderName := userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))
	output := BuildOutput(cfg, message, senderName, userNames, nil, media.notes, chatTitle)

	var replyToMsgID *int
	if message.Link != nil {
		if linkType, ok := message.Link["type"].(string); ok && linkType == "REPLY" {
			if replyMsg, ok := message.Link["message"].(map[string]interface{}); ok {
				if replyIDVal := replyMsg["id"]; replyIDVal != nil {
					rid := src.ParseID(replyIDVal)
					if rid != 0 {
						existingReply, _ := db.GetMessageByMaxID(int64(rid))
						if existingReply != nil {
							tgID := int(safeInt64(existingReply, "tg_message_id"))
							if tgID != 0 {
								replyToMsgID = &tgID
							}
						}
					}
				}
			}
		}
	}

	var tgMsgID int

	hasMediaFiles := len(images) > 0 || len(videos) > 0 || len(files) > 0
	hasAudio := len(audios) > 0
	hasAudioFiles := len(audioFiles) > 0

	bridgeLog.Debugf("Sending message %d to Telegram (hasMedia=%v, audioCount=%d, audioFileCount=%d)", message.ID, hasMediaFiles, len(audios), len(audioFiles))

	if !hasMediaFiles && !hasAudio && !hasAudioFiles {
		var err error
		tgMsgID, err = sender.SendMessage(output, message.ChatID, replyToMsgID)
		if err != nil {
			bridgeLog.Errorf("Failed to send message to Telegram: %v", err)
			return
		}
	} else {
		if hasMediaFiles {
			allFiles := append(append([]*src.MediaFile{}, images...), append(videos, files...)...)
			caption := output
			if hasAudio || hasAudioFiles {
				caption = ""
			}
			mediaGroupIDs, err := sender.SendMediaGroup(allFiles, caption, message.ChatID, replyToMsgID)
			if err != nil {
				bridgeLog.Errorf("Failed to send media group to Telegram: %v", err)
				return
			}
			if len(mediaGroupIDs) > 0 {
				tgMsgID = mediaGroupIDs[0]
			}
		}

		if hasAudioFiles {
			for _, audioFile := range audioFiles {
				caption := ""
				if !hasMediaFiles && !hasAudio {
					caption = output
				}
				audioMsgID, err := sender.SendAudio(audioFile, caption, message.ChatID, replyToMsgID)
				if err != nil {
					bridgeLog.Errorf("Failed to send audio file to Telegram: %v", err)
				} else if tgMsgID == 0 {
					tgMsgID = audioMsgID
				}
			}
		}

		if hasAudio {
			for i, audio := range audios {
				dur := 0
				if i < len(audioDurations) {
					dur = audioDurations[i]
				}
				_, err := sender.SendVoice(audio, message.ChatID, replyToMsgID, dur)
				if err != nil {
					bridgeLog.Errorf("Failed to send voice to Telegram: %v", err)
				}
			}
		}

		if hasAudio || (hasAudioFiles && hasMediaFiles) {
			textMsgID, err := sender.SendMessage(output, message.ChatID, nil)
			if err != nil {
				bridgeLog.Errorf("Failed to send audio caption message to Telegram: %v", err)
			} else if tgMsgID == 0 {
				tgMsgID = textMsgID
			}
		}
	}

	ts := src.GetMessageTime(message)
	db.AddMessage(int64(message.ID), int64(tgMsgID), int64(message.SenderID), ts, 0)
	bridgeLog.Infof("Message %d sent to Telegram with TG ID %d", message.ID, tgMsgID)
	client.MarkAsRead(message)
}

func HandleEditedMessage(client *src.Client, db *src.Database, sender *src.TelegramSender, message src.Message, userNames *src.SafeMap, channelNames *src.SafeIntMap, cfg *src.Config) {
	route := sender.FindRoute(message.ChatID)
	if route == nil {
		return
	}

	existing, err := db.GetMessageByMaxID(int64(message.ID))
	if err != nil || existing == nil {
		bridgeLog.Debugf("Edited message %d not found in database", message.ID)
		return
	}

	resolveContact(client, userNames, message.SenderID)

	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		resolveContact(client, userNames, *message.ForwardedMessage.SenderID)
	}

	senderName := userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))
	output := BuildOutput(cfg, message, senderName, userNames, nil, nil, chatTitleResolver(client, userNames, message))

	tgMsgID := int(safeInt64(existing, "tg_message_id"))
	if tgMsgID == 0 {
		bridgeLog.Warnf("Edited message %d has no valid tg_message_id in database, skipping", message.ID)
		return
	}

	hasAttachments := len(message.Attaches) > 0
	if message.ForwardedMessage != nil {
		hasAttachments = hasAttachments || len(message.ForwardedMessage.Attaches) > 0
	}

	if hasAttachments {
		err = sender.EditMessageCaption(tgMsgID, output, message.ChatID)
		if err != nil {
			err = sender.EditMessageText(tgMsgID, output, message.ChatID)
		}
	} else {
		err = sender.EditMessageText(tgMsgID, output, message.ChatID)
	}
	if err != nil {
		bridgeLog.Errorf("Failed to edit message %d in Telegram: %v", message.ID, err)
	} else {
		bridgeLog.Infof("Message %d edited in Telegram", message.ID)
		editTime := src.GetMessageTime(message)
		if message.UpdateTime != nil {
			editTime = *message.UpdateTime
		}
		if editTime > 0 {
			db.UpdateMessageEditedAt(int64(message.ID), editTime)
		}
	}
}

func HandleDeletedMessage(client *src.Client, db *src.Database, sender *src.TelegramSender, message src.Message, userNames *src.SafeMap, channelNames *src.SafeIntMap, cfg *src.Config) {
	route := sender.FindRoute(message.ChatID)
	if route == nil {
		return
	}

	existing, err := db.GetMessageByMaxID(int64(message.ID))
	if err != nil || existing == nil {
		bridgeLog.Debugf("Deleted message %d not found in database", message.ID)
		return
	}

	tgMsgID := int(safeInt64(existing, "tg_message_id"))
	if tgMsgID == 0 {
		bridgeLog.Warnf("Deleted message %d has no valid tg_message_id in database, skipping", message.ID)
		return
	}

	if !cfg.SaveDeleted {
		err = sender.DeleteMessage(tgMsgID, message.ChatID)
		if err != nil {
			bridgeLog.Errorf("Failed to delete message %d in Telegram: %v", message.ID, err)
		} else {
			db.DeleteMessageByMaxID(int64(message.ID))
			bridgeLog.Infof("Message %d deleted from Telegram and database", message.ID)
		}
		return
	}

	resolveContact(client, userNames, message.SenderID)

	if message.ForwardedMessage != nil && message.ForwardedMessage.SenderID != nil {
		resolveContact(client, userNames, *message.ForwardedMessage.SenderID)
	}

	senderName := userNames.GetOrDefault(strconv.Itoa(message.SenderID), strconv.Itoa(message.SenderID))

	var deletionTimestamp int64
	if message.UpdateTime != nil {
		deletionTimestamp = *message.UpdateTime
	} else {
		deletionTimestamp = time.Now().Unix()
	}

	output := BuildOutput(cfg, message, senderName, userNames, &deletionTimestamp, nil, chatTitleResolver(client, userNames, message))

	hasAttachments := len(message.Attaches) > 0
	if message.ForwardedMessage != nil {
		hasAttachments = hasAttachments || len(message.ForwardedMessage.Attaches) > 0
	}

	if hasAttachments {
		err = sender.EditMessageCaption(tgMsgID, output, message.ChatID)
		if err != nil {
			err = sender.EditMessageText(tgMsgID, output, message.ChatID)
		}
	} else {
		err = sender.EditMessageText(tgMsgID, output, message.ChatID)
	}

	if err != nil {
		bridgeLog.Errorf("Failed to edit deleted message %d in Telegram: %v", message.ID, err)
	} else {
		bridgeLog.Infof("Message %d marked as deleted (edited with marker)", message.ID)
	}
}

func SyncChatHistory(client *src.Client, db *src.Database, sender *src.TelegramSender, userNames *src.SafeMap, channelNames *src.SafeIntMap, cfg *src.Config, chatID int) {
	bridgeLog.Infof("Starting chat history synchronization for chat %d...", chatID)

	client.OpenChat(chatID)
	messages, err := client.GetMessages(chatID, cfg.SyncHistoryDepth, 0, nil)
	if err != nil {
		bridgeLog.Errorf("Failed to get chat history: %v", err)
		return
	}

	for _, msg := range messages {
		if msg.Status == src.MessageStatusREMOVED {
			continue
		}

		existing, _ := db.GetMessageByMaxID(int64(msg.ID))
		if existing == nil {
			bridgeLog.Infof("Found historical message %d, sending to Telegram", msg.ID)
			ProcessMessage(client, db, sender, msg, userNames, channelNames, cfg)
		} else {
			if msg.Status == src.MessageStatusEDITED {
				updateTime := src.GetMessageTime(msg)
				if msg.UpdateTime != nil {
					updateTime = *msg.UpdateTime
				}
				storedEditTime := safeInt64(existing, "edited_at")
				if updateTime > storedEditTime {
					bridgeLog.Infof("Message %d was edited, updating in Telegram", msg.ID)
					HandleEditedMessage(client, db, sender, msg, userNames, channelNames, cfg)
				}
			}
		}
	}

	bridgeLog.Infof("Chat history synchronization completed.")
}

func main() {
	configPath := "data/config.yml"
	if len(os.Args) > 1 {
		configPath = os.Args[1]
	}

	cfg, err := src.LoadConfig(configPath)
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}

	if err := src.SetupLogger(cfg.Log, cfg.Timezone); err != nil {
		fmt.Printf("Failed to setup logger: %v\n", err)
		os.Exit(1)
	}
	defer src.CloseLogger()

	appLog.Infof("Starting %s...", src.GetVersionInfo())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	latestVersion, updateAvailable, err := src.CheckForUpdates(ctx)
	cancel()

	if err != nil {
		appLog.Warnf("Failed to check for updates: %v", err)
	} else if updateAvailable {
		appLog.Infof("New version available: %s (current: %s). Download: https://github.com/mochensky/max2tg/releases/latest", latestVersion, src.AppVersion)
	} else {
		appLog.Infof("Application is up to date (%s)", src.AppVersion)
	}

	src.UpdateClientVersions(cfg)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-stop
		appLog.Infof("Stopped!")
		os.Exit(0)
	}()

	db, err := src.NewDatabase(cfg.DBPath)
	if err != nil {
		appLog.Errorf("Failed to initialize database: %v", err)
		return
	}
	defer db.Close()

	src.StartDownloadCleanup(cfg)

	telegramSender := src.NewTelegramSender(cfg.TGToken, cfg.ChatRoutes, cfg)
	telegramSender.CheckAutoTopicsChat()

	userNames := src.NewSafeMap()
	channelNames := src.NewSafeIntMap()

	client := src.NewClient(cfg)

	client.OnMessage(func(message src.Message) {
		ProcessMessage(client, db, telegramSender, message, userNames, channelNames, cfg)
	})

	client.OnEdited(func(message src.Message) {
		HandleEditedMessage(client, db, telegramSender, message, userNames, channelNames, cfg)
	})

	client.OnDeleted(func(message src.Message) {
		HandleDeletedMessage(client, db, telegramSender, message, userNames, channelNames, cfg)
	})

	sendDebug := func(text string) {
		if cfg.TGDebugUserID == 0 {
			return
		}
		if err := telegramSender.SendDebugMessage(text, cfg.TGDebugUserID); err != nil {
			appLog.Warnf("Failed to send debug message: %v", err)
		}
	}

	client.OnDisconnected(func(reason string) {
		appLog.Warnf("Disconnected: %s", reason)
		client.ResetOpenChat()
		sendDebug(cfg.Formatter.Disconnected(reason))
	})

	client.OnAuthenticationFailure(func(err error) {
		appLog.Errorf("MAX session is no longer valid: %v", err)
		sendDebug(cfg.Formatter.SessionExpired(err))
	})

	client.OnAuthenticationRestored(func() {
		appLog.Infof("MAX session restored")
		sendDebug(cfg.Formatter.SessionRestored())
	})

	client.OnAfterReconnect(func() {
		appLog.Infof("Reconnected!")
		sendDebug(cfg.Formatter.Reconnected())
		client.EmulateWebClient()
		for _, route := range telegramSender.GetRoutes() {
			SyncChatHistory(client, db, telegramSender, userNames, channelNames, cfg, route.MaxChatID)
		}
	})

	if err := client.Start(); err != nil {
		appLog.Errorf("Failed to start client: %v", err)
		return
	}

	me := client.GetMe()
	if me == nil {
		appLog.Errorf("Failed to get client info")
		return
	}
	appLog.Infof("Connected as %s (ID: %d)", me.FirstName, me.ID)

	client.EmulateWebClient()

	for _, route := range cfg.ChatRoutes {
		targetChat := client.GetChat(route.MaxChatID)
		if targetChat == nil {
			appLog.Warnf("Chat %d not found", route.MaxChatID)
			continue
		}

		for userID := range targetChat.Participants {
			resolveContact(client, userNames, userID)
		}

		SyncChatHistory(client, db, telegramSender, userNames, channelNames, cfg, route.MaxChatID)
	}

	select {}
}
