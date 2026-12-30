package src

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"text/template"
)

const hangupTypeHungUp = "HUNGUP"

var vcardPhonePattern = regexp.MustCompile(`(?mi)^(?:item\d+\.)?TEL[^:\r\n]*:([^\r\n]+)`)

type LinkButton struct {
	Text string
	URL  string
}

const (
	pollMultipleAnswers = 2
	pollClosed          = 8
	pollAnonymous       = 1

	telegramButtonsInRow = 8
	telegramMaxButtons   = 100
)

type richText struct {
	text    string
	linked  string
	links   string
	buttons [][]LinkButton
}

func plainText(text string) richText {
	return richText{text: text, linked: text}
}

func (r richText) split(firstLimit int) []richText {
	texts := splitText(r.text, firstLimit, telegramTextLimit)
	if len(texts) == 1 {
		return []richText{r}
	}
	parts := make([]richText, len(texts))
	for i, text := range texts {
		parts[i] = plainText(text)
	}
	if last := &parts[len(parts)-1]; len(r.buttons) > 0 {
		last.linked = last.text + "\n\n" + r.links
		last.links = r.links
		last.buttons = r.buttons
	}
	return parts
}

func firstString(data map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := data[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func parseFloat(value interface{}) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	}
	return 0
}

func parseExtraAttachment(attachment *Attachment, data map[string]interface{}) {
	switch attachment.Type {
	case AttachmentTypeSticker:
		attachment.StickerID = ParseID(data["stickerId"])
		attachment.URL = firstString(data, "url", "previewUrl", "firstUrl")
		attachment.AnimationURL = firstString(data, "lottieUrl")
	case AttachmentTypeContact:
		attachment.FirstName = firstString(data, "firstName", "name")
		attachment.LastName = firstString(data, "lastName")
		attachment.VCard = firstString(data, "vcfBody")
		attachment.Phone = firstString(data, "phone")
		if attachment.Phone == "" {
			if match := vcardPhonePattern.FindStringSubmatch(attachment.VCard); match != nil {
				attachment.Phone = strings.TrimSpace(match[1])
			}
		}
	case AttachmentTypeLocation:
		attachment.Latitude = parseFloat(data["latitude"])
		attachment.Longitude = parseFloat(data["longitude"])
	case AttachmentTypeShare:
		attachment.URL = firstString(data, "url")
		attachment.Title = firstString(data, "title", "host")
	case AttachmentTypePoll:
		attachment.Title = firstString(data, "title")
		attachment.PollSettings, _ = parseInt(data["settings"])
		answers, _ := data["answers"].([]interface{})
		for _, item := range answers {
			if answer, ok := item.(map[string]interface{}); ok {
				attachment.Answers = append(attachment.Answers, firstString(answer, "text"))
			}
		}
	case AttachmentTypeMusic:
		attachment.Title = firstString(data, "title")
		attachment.Artist = firstString(data, "artistName")
	case AttachmentTypeCall:
		attachment.CallType = firstString(data, "callType")
		attachment.HangupType = firstString(data, "hangupType")
		attachment.URL = firstString(data, "joinLink")
	case AttachmentTypeKeyboard:
		keyboard, _ := data["keyboard"].(map[string]interface{})
		rows, _ := keyboard["buttons"].([]interface{})
		for _, row := range rows {
			buttons, _ := row.([]interface{})
			var links []LinkButton
			for _, item := range buttons {
				button, _ := item.(map[string]interface{})
				link := LinkButton{Text: firstString(button, "text"), URL: firstString(button, "url")}
				if isWebLink(link.URL) {
					if link.Text == "" {
						link.Text = link.URL
					}
					links = append(links, link)
				}
			}
			for len(links) > 0 {
				size := min(len(links), telegramButtonsInRow)
				attachment.Buttons = append(attachment.Buttons, links[:size])
				links = links[size:]
			}
		}
	}
}

func isWebLink(link string) bool {
	parsed, err := url.Parse(link)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func withoutCaption(attach Attachment) bool {
	switch attach.Type {
	case AttachmentTypeSticker, AttachmentTypeAudio, AttachmentTypePoll, AttachmentTypeLocation:
		return true
	case AttachmentTypeContact:
		return attach.Phone != ""
	case AttachmentTypeVideo:
		return attach.VideoType == videoTypeNote
	}
	return false
}

func onlyWithoutCaption(message Message) bool {
	text, attaches := message.Text, message.Attaches
	if message.ForwardedMessage != nil {
		text += message.ForwardedMessage.Text
		attaches = append(append([]Attachment{}, attaches...), message.ForwardedMessage.Attaches...)
	}
	for _, attach := range attaches {
		if !withoutCaption(attach) {
			return false
		}
	}
	return len(attaches) > 0 && strings.TrimSpace(text) == ""
}

func linkButtons(message Message) [][]LinkButton {
	attaches := message.Attaches
	if message.ForwardedMessage != nil {
		attaches = append(append([]Attachment{}, attaches...), message.ForwardedMessage.Attaches...)
	}

	media, count := 0, 0
	var buttons [][]LinkButton
	for _, attach := range attaches {
		if withoutCaption(attach) {
			continue
		}
		switch attach.Type {
		case AttachmentTypePhoto, AttachmentTypeVideo, AttachmentTypeFile:
			media++
		case AttachmentTypeKeyboard:
			for _, row := range attach.Buttons {
				buttons = append(buttons, row)
				count += len(row)
			}
		}
	}
	if media > 1 || count > telegramMaxButtons {
		return nil
	}
	return buttons
}

func containsLink(text, link string) bool {
	_, address, _ := strings.Cut(link, "://")
	return strings.Contains(html.UnescapeString(text), strings.TrimSuffix(address, "/"))
}

func (f *Formatter) PollText(attach Attachment) string {
	return f.renderPoll(f.pollText, attach)
}

func (f *Formatter) renderPoll(t *template.Template, attach Attachment) string {
	answers := make([]string, len(attach.Answers))
	for i, answer := range attach.Answers {
		answers[i] = EscapeHTML(answer)
	}
	return f.render(t, struct {
		Title   string
		Answers []string
	}{EscapeHTML(attach.Title), answers})
}

func (f *Formatter) describeAttachment(attach Attachment, text string) string {
	if f.noteOnly && withoutCaption(attach) {
		switch attach.Type {
		case AttachmentTypeSticker:
			return f.Sticker()
		case AttachmentTypeAudio:
			return f.render(f.voice, struct{}{})
		case AttachmentTypeVideo:
			return f.render(f.videoNote, struct{}{})
		}
	}
	switch attach.Type {
	case AttachmentTypeContact:
		name := strings.TrimSpace(attach.FirstName + " " + attach.LastName)
		return f.render(f.contact, struct{ Name, Phone string }{EscapeHTML(name), EscapeHTML(attach.Phone)})
	case AttachmentTypeLocation:
		return f.render(f.locationNote, struct{ Latitude, Longitude float64 }{attach.Latitude, attach.Longitude})
	case AttachmentTypePoll:
		return f.renderPoll(f.poll, attach)
	case AttachmentTypeMusic:
		return f.render(f.music, struct{ Title, Artist string }{EscapeHTML(attach.Title), EscapeHTML(attach.Artist)})
	case AttachmentTypeCall:
		return f.render(f.call, struct {
			Video  bool
			Missed bool
			URL    string
		}{attach.CallType == "VIDEO", attach.HangupType != hangupTypeHungUp, EscapeHTML(attach.URL)})
	case AttachmentTypeShare:
		if isWebLink(attach.URL) && !containsLink(text, attach.URL) {
			return f.Link(attach.Title, attach.URL)
		}
	case AttachmentTypeKeyboard:
		var links []string
		for _, row := range attach.Buttons {
			for _, button := range row {
				links = append(links, f.Link(button.Text, button.URL))
			}
		}
		return strings.Join(links, "\n")
	case AttachmentTypeStoryReply:
		return f.render(f.storyReply, struct{}{})
	case AttachmentTypeUnsupported, AttachmentTypeWidget, AttachmentTypeApp:
		return f.render(f.unsupported, struct{ Type string }{EscapeHTML(string(attach.Type))})
	}
	return ""
}

func (f *Formatter) buttonLinks(message Message) string {
	var links []string
	for _, row := range linkButtons(message) {
		for _, button := range row {
			links = append(links, f.Link(button.Text, button.URL))
		}
	}
	return strings.Join(links, "\n")
}

func (f *Formatter) WithAttachments(text string, attaches []Attachment, buttonsAsText bool) string {
	parts := []string{}
	if strings.TrimSpace(text) != "" {
		parts = append(parts, text)
	}
	for _, attach := range attaches {
		if attach.Type == AttachmentTypeKeyboard && !buttonsAsText {
			continue
		}
		if description := f.describeAttachment(attach, text); strings.TrimSpace(description) != "" {
			parts = append(parts, description)
		}
	}
	if len(parts) == 0 {
		return text
	}
	return strings.Join(parts, "\n\n")
}
