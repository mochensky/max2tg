package src

import (
	"html"
	"sort"
	"strconv"
	"strings"
	"time"
)

func ParseID(idValue interface{}) int {
	if idValue == nil {
		return 0
	}

	if idFloat, ok := idValue.(float64); ok {
		return int(idFloat)
	}

	if idStr, ok := idValue.(string); ok {
		if parsed, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			return int(parsed)
		}
	}

	if idInt, ok := idValue.(int); ok {
		return idInt
	}

	if idInt64, ok := idValue.(int64); ok {
		return int(idInt64)
	}

	return 0
}

func parseInt64(value interface{}) (int64, bool) {
	if value == nil {
		return 0, false
	}

	if f, ok := value.(float64); ok {
		return int64(f), true
	}

	if s, ok := value.(string); ok {
		if parsed, err := strconv.ParseInt(s, 10, 64); err == nil {
			return parsed, true
		}
	}

	if i, ok := value.(int64); ok {
		return i, true
	}

	if i, ok := value.(int); ok {
		return int64(i), true
	}

	return 0, false
}

func utf16IndexToPyIndex(text string, utf16Index int) int {
	if utf16Index <= 0 {
		return 0
	}

	codeUnits := 0
	byteOffset := 0
	for _, r := range text {
		units := 1
		if r > 0xFFFF {
			units = 2
		}
		if codeUnits+units > utf16Index {
			break
		}
		codeUnits += units
		switch {
		case r < 0x80:
			byteOffset += 1
		case r < 0x800:
			byteOffset += 2
		case r < 0x10000:
			byteOffset += 3
		default:
			byteOffset += 4
		}
		if codeUnits == utf16Index {
			break
		}
	}
	return byteOffset
}

func linkURL(elem map[string]interface{}) string {
	if elemType, _ := elem["type"].(string); elemType != "LINK" {
		return ""
	}
	attributes, _ := elem["attributes"].(map[string]interface{})
	url, _ := attributes["url"].(string)
	return url
}

func overlapsLink(elements []map[string]interface{}, from, length int) bool {
	for _, elem := range elements {
		if linkURL(elem) == "" {
			continue
		}
		linkFrom, _ := parseInt(elem["from"])
		linkLength, _ := parseInt(elem["length"])
		if linkFrom < from+length && from < linkFrom+linkLength {
			return true
		}
	}
	return false
}

func parseHTMLText(text string, elements []map[string]interface{}) string {
	if len(elements) == 0 {
		return html.EscapeString(text)
	}

	type Event struct {
		Pos   int
		Other int
		Index int
		Kind  string
		Open  string
		Close string
	}

	var events []Event

	for index, elem := range elements {
		elemType, ok := elem["type"].(string)
		if !ok {
			continue
		}
		startUTF16 := 0
		if v, ok := parseInt(elem["from"]); ok {
			startUTF16 = v
		}
		lengthUTF16 := 0
		if v, ok := parseInt(elem["length"]); ok {
			lengthUTF16 = v
		}
		if lengthUTF16 <= 0 {
			continue
		}

		start := utf16IndexToPyIndex(text, startUTF16)
		end := utf16IndexToPyIndex(text, startUTF16+lengthUTF16)
		if start >= end {
			continue
		}

		var tagOpen, tagClose string
		switch elemType {
		case "STRONG", "HEADING":
			tagOpen = "<b>"
			tagClose = "</b>"
		case "EMPHASIZED":
			tagOpen = "<i>"
			tagClose = "</i>"
		case "UNDERLINE":
			tagOpen = "<u>"
			tagClose = "</u>"
		case "STRIKETHROUGH":
			tagOpen = "<s>"
			tagClose = "</s>"
		case "QUOTE":
			tagOpen = "<blockquote>"
			tagClose = "</blockquote>"
		case "MONOSPACED", "CODE":
			if overlapsLink(elements, startUTF16, lengthUTF16) {
				continue
			}
			tagOpen = "<code>"
			tagClose = "</code>"
		case "LINK":
			url := linkURL(elem)
			if url == "" {
				continue
			}
			tagOpen = "<a href=\"" + html.EscapeString(url) + "\">"
			tagClose = "</a>"
		default:
			continue
		}

		events = append(events, Event{Pos: start, Other: end, Index: index, Kind: "open", Open: tagOpen, Close: tagClose})
		events = append(events, Event{Pos: end, Other: start, Index: index, Kind: "close"})
	}

	if len(events) == 0 {
		return html.EscapeString(text)
	}

	sort.Slice(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.Pos != b.Pos {
			return a.Pos < b.Pos
		}
		if a.Kind != b.Kind {
			return a.Kind == "close"
		}
		if a.Other != b.Other {
			return a.Other > b.Other
		}
		if a.Kind == "close" {
			return a.Index > b.Index
		}
		return a.Index < b.Index
	})

	var result strings.Builder
	pos := 0
	stack := []Event{}

	for _, event := range events {
		if event.Pos > pos {
			chunk := text[pos:event.Pos]
			result.WriteString(html.EscapeString(chunk))
			pos = event.Pos
		}

		if event.Kind == "open" {
			result.WriteString(event.Open)
			stack = append(stack, event)
			continue
		}

		idx := len(stack) - 1
		for stack[idx].Index != event.Index {
			idx--
		}
		for i := len(stack) - 1; i >= idx; i-- {
			result.WriteString(stack[i].Close)
		}
		stack = append(stack[:idx], stack[idx+1:]...)
		for _, inner := range stack[idx:] {
			result.WriteString(inner.Open)
		}
	}

	if pos < len(text) {
		result.WriteString(html.EscapeString(text[pos:]))
	}

	return result.String()
}

func parseAttachment(attachData map[string]interface{}) *Attachment {
	attachType, ok := attachData["_type"].(string)
	if !ok {
		return nil
	}

	normalizedType := strings.ToLower(attachType)
	attachment := Attachment{Type: AttachmentType(normalizedType)}

	switch normalizedType {
	case "control":
		if event, ok := attachData["event"].(string); ok {
			attachment.Event = event
		}
		attachment.Title = firstString(attachData, "title")
		attachment.Message = firstString(attachData, "message", "shortMessage")
		if userIds, ok := attachData["userIds"].([]interface{}); ok {
			for _, uid := range userIds {
				parsedID := ParseID(uid)
				if parsedID != 0 {
					attachment.UserIDs = append(attachment.UserIDs, parsedID)
				}
			}
		}
		if userIdVal := attachData["userId"]; userIdVal != nil {
			uid := ParseID(userIdVal)
			if uid != 0 {
				attachment.UserID = &uid
			}
		}
	case "photo":
		if previewData, ok := attachData["previewData"].(string); ok {
			attachment.PreviewData = &previewData
		}
		if baseUrl, ok := attachData["baseUrl"].(string); ok {
			attachment.BaseURL = baseUrl
		}
		if mp4URL, ok := attachData["mp4Url"].(string); ok {
			attachment.MP4URL = mp4URL
		}
		if photoToken, ok := attachData["photoToken"].(string); ok {
			attachment.PhotoToken = photoToken
		}
		attachment.PhotoID = ParseID(attachData["photoId"])
		if width, ok := parseInt(attachData["width"]); ok {
			w := width
			attachment.Width = &w
		}
		if height, ok := parseInt(attachData["height"]); ok {
			h := height
			attachment.Height = &h
		}
	case "video":
		attachment.VideoID = ParseID(attachData["videoId"])
		if token, ok := attachData["token"].(string); ok {
			attachment.Token = token
		}
		if videoType, ok := parseInt(attachData["videoType"]); ok {
			attachment.VideoType = videoType
		}
		if thumbnail, ok := attachData["thumbnail"].(string); ok {
			attachment.Thumbnail = thumbnail
		}
		if previewData, ok := attachData["previewData"].(string); ok {
			attachment.PreviewData = &previewData
		}
		if duration, ok := parseInt(attachData["duration"]); ok {
			d := duration
			attachment.Duration = &d
		}
		if width, ok := parseInt(attachData["width"]); ok {
			w := width
			attachment.Width = &w
		}
		if height, ok := parseInt(attachData["height"]); ok {
			h := height
			attachment.Height = &h
		}
	case "file":
		if fileName, ok := attachData["name"].(string); ok {
			attachment.FileName = fileName
		}
		if fileSize, ok := parseInt(attachData["size"]); ok {
			attachment.FileSize = fileSize
		}
		attachment.FileID = ParseID(attachData["fileId"])
		if token, ok := attachData["token"].(string); ok {
			attachment.Token = token
		}
		if mimeType, ok := attachData["mimeType"].(string); ok {
			attachment.MimeType = &mimeType
		}
	case "audio":
		attachment.AudioID = ParseID(attachData["audioId"])
		if url, ok := attachData["url"].(string); ok {
			attachment.AudioURL = url
		}
		if token, ok := attachData["token"].(string); ok {
			attachment.AudioToken = token
		}
		if duration, ok := parseInt(attachData["duration"]); ok {
			d := duration
			attachment.AudioDuration = &d
		}
		if transcriptionStatus, ok := attachData["transcriptionStatus"].(string); ok {
			attachment.TranscriptionStatus = transcriptionStatus
		}
	default:
		parseExtraAttachment(&attachment, attachData)
	}

	return &attachment
}

func parseForwardedMessage(linkData map[string]interface{}) *ForwardedMessage {
	messageData, _ := linkData["message"].(map[string]interface{})
	if messageData == nil {
		return nil
	}

	forwarded := &ForwardedMessage{}

	forwarded.ID = ParseID(messageData["id"])
	if text, ok := messageData["text"].(string); ok {
		forwarded.Text = text
	}

	var elements []map[string]interface{}
	if elems, ok := messageData["elements"].([]interface{}); ok {
		elements = make([]map[string]interface{}, len(elems))
		for i, elem := range elems {
			if m, ok := elem.(map[string]interface{}); ok {
				elements[i] = m
			}
		}
	}
	formatted := parseHTMLText(forwarded.Text, elements)
	forwarded.FormattedHTMLText = &formatted

	if timeVal, ok := parseInt64(messageData["time"]); ok {
		t := timeVal
		forwarded.Time = &t
	}
	if msgType, ok := messageData["type"].(string); ok {
		forwarded.Type = &msgType
	}
	if status, ok := messageData["status"].(string); ok {
		switch status {
		case "EDITED":
			forwarded.Status = MessageStatusEDITED
		case "REMOVED":
			forwarded.Status = MessageStatusREMOVED
		default:
			forwarded.Status = MessageStatusNORMAL
		}
	} else {
		forwarded.Status = MessageStatusNORMAL
	}

	if senderVal := messageData["sender"]; senderVal != nil {
		sid := ParseID(senderVal)
		forwarded.SenderID = &sid
	}

	if channelData, ok := messageData["channel"].(map[string]interface{}); ok {
		channel := &Channel{}
		channel.ID = ParseID(channelData["id"])
		if name, ok := channelData["name"].(string); ok {
			channel.Name = name
		}
		if link, ok := channelData["link"].(string); ok {
			channel.Link = &link
		}
		if accessType, ok := channelData["accessType"].(string); ok {
			channel.AccessType = &accessType
		}
		if iconUrl, ok := channelData["iconUrl"].(string); ok {
			channel.IconURL = &iconUrl
		}
		forwarded.Channel = channel
	}

	if forwarded.Channel == nil {
		if chatName, ok := linkData["chatName"].(string); ok && chatName != "" {
			channel := &Channel{}
			channel.ID = ParseID(linkData["chatId"])
			channel.Name = chatName
			if accessType, ok := linkData["chatAccessType"].(string); ok {
				channel.AccessType = &accessType
			}
			if chatLink, ok := linkData["chatLink"].(string); ok {
				channel.Link = &chatLink
			}
			if chatIconUrl, ok := linkData["chatIconUrl"].(string); ok {
				channel.IconURL = &chatIconUrl
			}
			forwarded.Channel = channel
		}
	}

	if elements, ok := messageData["elements"].([]interface{}); ok {
		forwarded.Elements = make([]map[string]interface{}, len(elements))
		for i, elem := range elements {
			if m, ok := elem.(map[string]interface{}); ok {
				forwarded.Elements[i] = m
			}
		}
	}

	if attaches, ok := messageData["attaches"].([]interface{}); ok {
		for _, attach := range attaches {
			if attachMap, ok := attach.(map[string]interface{}); ok {
				if parsed := parseAttachment(attachMap); parsed != nil {
					forwarded.Attaches = append(forwarded.Attaches, *parsed)
				}
			}
		}
	}

	if link, ok := messageData["link"].(map[string]interface{}); ok {
		forwarded.Link = link
	}

	if cidVal := messageData["cid"]; cidVal != nil {
		c := ParseID(cidVal)
		forwarded.CID = &c
	}

	return forwarded
}

func parseMessage(messageData map[string]interface{}, chatID int) Message {
	msg := Message{
		ChatID: chatID,
	}

	msg.ID = ParseID(messageData["id"])
	msg.SenderID = ParseID(messageData["sender"])
	if text, ok := messageData["text"].(string); ok {
		msg.Text = text
	}
	if timeVal, ok := parseInt64(messageData["time"]); ok {
		t := timeVal
		msg.Time = &t
	}
	if updateTime, ok := parseInt64(messageData["updateTime"]); ok {
		ut := updateTime
		msg.UpdateTime = &ut
	}
	if msgType, ok := messageData["type"].(string); ok {
		msg.Type = &msgType
	}
	if status, ok := messageData["status"].(string); ok {
		switch status {
		case "EDITED":
			msg.Status = MessageStatusEDITED
		case "REMOVED":
			msg.Status = MessageStatusREMOVED
		default:
			msg.Status = MessageStatusNORMAL
		}
	} else {
		msg.Status = MessageStatusNORMAL
	}

	if elements, ok := messageData["elements"].([]interface{}); ok {
		msg.Elements = make([]map[string]interface{}, len(elements))
		for i, elem := range elements {
			if m, ok := elem.(map[string]interface{}); ok {
				msg.Elements[i] = m
			}
		}
	}

	if attaches, ok := messageData["attaches"].([]interface{}); ok {
		for _, attach := range attaches {
			if attachMap, ok := attach.(map[string]interface{}); ok {
				if parsed := parseAttachment(attachMap); parsed != nil {
					msg.Attaches = append(msg.Attaches, *parsed)
				}
			}
		}
	}

	if link, ok := messageData["link"].(map[string]interface{}); ok {
		msg.Link = link
		if linkType, ok := link["type"].(string); ok && linkType == "FORWARD" {
			msg.ForwardedMessage = parseForwardedMessage(link)
		}
	}

	if reactionInfo, ok := messageData["reactionInfo"].(map[string]interface{}); ok {
		msg.ReactionInfo = reactionInfo
	}

	if cidVal := messageData["cid"]; cidVal != nil {
		c := ParseID(cidVal)
		msg.CID = &c
	}

	formatted := parseHTMLText(msg.Text, msg.Elements)
	msg.FormattedHTMLText = &formatted

	return msg
}

func parseProfile(payload map[string]interface{}) Me {
	me := Me{}

	if profileData, ok := payload["profile"].(map[string]interface{}); ok {
		if contact, ok := profileData["contact"].(map[string]interface{}); ok {
			me.ID = ParseID(contact["id"])
			me.Phone = ParseID(contact["phone"])
			me.AccountStatus = ParseID(contact["accountStatus"])
			if updateTimeVal := contact["updateTime"]; updateTimeVal != nil {
				if ut, ok := parseInt64(updateTimeVal); ok {
					me.UpdateTime = &ut
				}
			}
			if options, ok := contact["options"].([]interface{}); ok {
				me.Options = make([]string, len(options))
				for i, opt := range options {
					if optStr, ok := opt.(string); ok {
						me.Options[i] = optStr
					}
				}
			}
			if names, ok := contact["names"].([]interface{}); ok && len(names) > 0 {
				if nameMap, ok := names[0].(map[string]interface{}); ok {
					if firstName, ok := nameMap["firstName"].(string); ok {
						me.FirstName = firstName
					}
					if lastName, ok := nameMap["lastName"].(string); ok {
						me.LastName = lastName
					}
					if name, ok := nameMap["name"].(string); ok {
						me.Name = name
					}
					if nameType, ok := nameMap["type"].(string); ok {
						me.NameType = nameType
					}
				}
			}
		}
		if profileOptions, ok := profileData["profileOptions"].([]interface{}); ok {
			me.ProfileOptions = make([]string, len(profileOptions))
			for i, opt := range profileOptions {
				if optStr, ok := opt.(string); ok {
					me.ProfileOptions[i] = optStr
				}
			}
		}
	}

	if videoChatHistory, ok := payload["videoChatHistory"].(bool); ok {
		me.VideoChatHistory = videoChatHistory
	}
	if chatMarker, ok := parseInt(payload["chatMarker"]); ok {
		me.ChatMarker = chatMarker
	}
	if timeVal, ok := parseInt64(payload["time"]); ok {
		t := timeVal
		me.Time = &t
	}
	if presence, ok := payload["presence"].(map[string]interface{}); ok {
		me.Presence = presence
	}
	if config, ok := payload["config"].(map[string]interface{}); ok {
		me.Config = config
	}

	return me
}

func parseChat(chatData map[string]interface{}) Chat {
	chat := Chat{}

	chat.ID = ParseID(chatData["id"])
	if title, ok := chatData["title"].(string); ok {
		chat.Title = title
	}
	if chatType, ok := chatData["type"].(string); ok {
		chat.Type = ChatType(chatType)
	}
	if status, ok := chatData["status"].(string); ok {
		chat.Status = status
	}
	if participants, ok := chatData["participants"].(map[string]interface{}); ok {
		chat.Participants = make(map[int]int)
		for k, v := range participants {
			key := ParseID(k)
			val := ParseID(v)
			chat.Participants[key] = val
		}
	}
	if created, ok := parseInt64(chatData["created"]); ok {
		c := created
		chat.Created = &c
	}
	if modified, ok := parseInt64(chatData["modified"]); ok {
		m := modified
		chat.Modified = &m
	}
	if joinTime, ok := parseInt64(chatData["joinTime"]); ok {
		j := joinTime
		chat.JoinTime = &j
	}
	if ownerVal := chatData["owner"]; ownerVal != nil {
		o := ParseID(ownerVal)
		chat.Owner = &o
	}

	if lastMessageData, ok := chatData["lastMessage"].(map[string]interface{}); ok {
		lastMsg := parseMessage(lastMessageData, chat.ID)
		chat.LastMessage = &lastMsg
	}

	return chat
}

func parseChats(chatsData []map[string]interface{}) []Chat {
	chats := make([]Chat, len(chatsData))
	for i, chatData := range chatsData {
		chats[i] = parseChat(chatData)
	}
	return chats
}

func parseContact(contactData map[string]interface{}) Contact {
	contact := Contact{}

	contact.ID = ParseID(contactData["id"])
	contact.AccountStatus = ParseID(contactData["accountStatus"])
	if updateTimeVal := contactData["updateTime"]; updateTimeVal != nil {
		if ut, ok := parseInt64(updateTimeVal); ok {
			contact.UpdateTime = &ut
		}
	}
	if options, ok := contactData["options"].([]interface{}); ok {
		contact.Options = make([]string, len(options))
		for i, opt := range options {
			if optStr, ok := opt.(string); ok {
				contact.Options[i] = optStr
			}
		}
	}
	if baseUrl, ok := contactData["baseUrl"].(string); ok {
		contact.BaseURL = &baseUrl
	}
	if baseRawUrl, ok := contactData["baseRawUrl"].(string); ok {
		contact.BaseRawURL = &baseRawUrl
	}
	if photoIdVal := contactData["photoId"]; photoIdVal != nil {
		pid := ParseID(photoIdVal)
		if pid != 0 {
			contact.PhotoID = &pid
		}
	}
	if link, ok := contactData["link"].(string); ok {
		contact.Link = &link
	}
	if genderVal := contactData["gender"]; genderVal != nil {
		g := ParseID(genderVal)
		if g != 0 {
			contact.Gender = &g
		}
	}
	if description, ok := contactData["description"].(string); ok {
		contact.Description = &description
	}
	if webApp, ok := contactData["webApp"].(string); ok {
		contact.WebApp = &webApp
	}

	if names, ok := contactData["names"].([]interface{}); ok && len(names) > 0 {
		if nameMap, ok := names[0].(map[string]interface{}); ok {
			if firstName, ok := nameMap["firstName"].(string); ok {
				contact.FirstName = firstName
			}
			if lastName, ok := nameMap["lastName"].(string); ok {
				contact.LastName = lastName
			}
		}
	}

	return contact
}

func parseContacts(contactsData []map[string]interface{}) []Contact {
	contacts := make([]Contact, len(contactsData))
	for i, contactData := range contactsData {
		contacts[i] = parseContact(contactData)
	}
	return contacts
}

func FormatTime(timestamp int64, loc *time.Location) string {
	if timestamp == 0 {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	tm := time.Unix(timestamp/1000, 0)
	return tm.In(loc).Format("02.01.2006 15:04:05")
}
