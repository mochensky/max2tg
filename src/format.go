package src

import (
	"bytes"
	"fmt"
	"html"
	"strings"
	"text/template"
	"time"
)

const (
	DefaultTimeFormat        = "02.01.2006 15:04:05"
	DefaultListSeparator     = ", "
	DefaultListLastSeparator = " и "

	DefaultMessageTemplate = `• {{.Sender}}
• {{.Time}}{{if .Edited}}
• [Редактировано {{.EditTime}}]{{end}}{{range .Notes}}
• {{.}}{{end}}{{if .Forwarded}}
• [Пересланное сообщение от {{.ForwardedFrom}}]{{end}}{{if .Deleted}}
• [Удалено {{.DeleteTime}}]{{end}}

{{.Text}}`

	DefaultEventTemplate = `• {{.Time}}

{{.Text}}`

	DefaultEventJoinTemplate   = `{{.User}} присоединился(-ась) к чату`
	DefaultEventAddTemplate    = `{{.Actor}} добавил(-а) {{.Users}} в чат`
	DefaultEventRemoveTemplate = `{{.Actor}} удалил(-а) {{.Users}} из чата`
	DefaultEventLeaveTemplate  = `{{.Actor}} покинул(-а) чат`
	DefaultEventCreateTemplate = `{{.Actor}} создал(-а) новый чат`

	DefaultEventRenameTemplate = `{{.Actor}} изменил(-а) название чата на "{{.Title}}"`
	DefaultEventPhotoTemplate  = `{{.Actor}} изменил(-а) фото чата`
	DefaultEventPinTemplate    = `{{.Actor}} закрепил(-а) сообщение`

	DefaultAttachmentStickerTemplate   = `[Стикер]`
	DefaultAttachmentVoiceTemplate     = `[Голосовое сообщение]`
	DefaultAttachmentVideoNoteTemplate = `[Видеосообщение]`
	DefaultAttachmentContactTemplate   = `Контакт: {{.Name}}{{if .Phone}}, {{.Phone}}{{end}}`
	DefaultAttachmentLocationTemplate  = `[Геопозиция]`
	DefaultAttachmentPollTemplate      = `[Опрос]`
	DefaultAttachmentPollTextTemplate  = `Опрос: {{.Title}}{{range .Answers}}
- {{.}}{{end}}`
	DefaultAttachmentMusicTemplate       = `Музыка: {{if .Artist}}{{.Artist}} - {{end}}{{.Title}}`
	DefaultAttachmentCallTemplate        = `{{if .Video}}Видеозвонок{{else}}Звонок{{end}}{{if .Missed}} без ответа{{end}}{{if .URL}}: {{.URL}}{{end}}`
	DefaultAttachmentLinkTemplate        = `<a href="{{.URL}}">{{.Title}}</a>`
	DefaultAttachmentStoryReplyTemplate  = `[Ответ на историю]`
	DefaultAttachmentUnsupportedTemplate = `[Вложение не поддерживается, откройте его в MAX]`

	DefaultDeletedTemplate      = `[Удалено {{.DeleteTime}}]`
	DefaultSendFailedTemplate   = `Не удалось отправить сообщение в MAX: {{.Error}}`
	DefaultFileTooLargeTemplate = `[Файл слишком много весит ({{.Size}})]`
	DefaultTopicTitleTemplate   = `{{.Title}}`

	DefaultDebugDisconnectedTemplate    = `Disconnected: {{.Reason}}`
	DefaultDebugReconnectedTemplate     = `Reconnected!`
	DefaultDebugSessionExpiredTemplate  = `MAX session is no longer valid ({{.Error}}). Update MAX_TOKEN in the .env file, the bot will pick it up automatically.`
	DefaultDebugSessionRestoredTemplate = `MAX session restored!`
)

type EventsFormatConfig struct {
	Join   string `yaml:"join"`
	Add    string `yaml:"add"`
	Remove string `yaml:"remove"`
	Leave  string `yaml:"leave"`
	Create string `yaml:"create"`
	Rename string `yaml:"rename"`
	Photo  string `yaml:"photo"`
	Pin    string `yaml:"pin"`
}

type AttachmentsFormatConfig struct {
	Sticker     string `yaml:"sticker"`
	Voice       string `yaml:"voice"`
	VideoNote   string `yaml:"video_note"`
	Contact     string `yaml:"contact"`
	Location    string `yaml:"location"`
	Poll        string `yaml:"poll"`
	PollText    string `yaml:"poll_text"`
	Music       string `yaml:"music"`
	Call        string `yaml:"call"`
	Link        string `yaml:"link"`
	StoryReply  string `yaml:"story_reply"`
	Unsupported string `yaml:"unsupported"`
}

type DebugFormatConfig struct {
	Disconnected    string `yaml:"disconnected"`
	Reconnected     string `yaml:"reconnected"`
	SessionExpired  string `yaml:"session_expired"`
	SessionRestored string `yaml:"session_restored"`
}

type MessageFormatConfig struct {
	TimeFormat        string                  `yaml:"time_format"`
	ListSeparator     *string                 `yaml:"list_separator"`
	ListLastSeparator *string                 `yaml:"list_last_separator"`
	Message           string                  `yaml:"message"`
	Event             string                  `yaml:"event"`
	Events            EventsFormatConfig      `yaml:"events"`
	Attachments       AttachmentsFormatConfig `yaml:"attachments"`
	Deleted           string                  `yaml:"deleted"`
	FileTooLarge      string                  `yaml:"file_too_large"`
	SendFailed        string                  `yaml:"send_failed"`
	TopicTitle        string                  `yaml:"topic_title"`
	Debug             DebugFormatConfig       `yaml:"debug"`
}

type MessageData struct {
	Sender        string
	SenderID      int
	ChatID        int
	MessageID     int
	Time          string
	Timestamp     int64
	Edited        bool
	EditTime      string
	Deleted       bool
	DeleteTime    string
	Forwarded     bool
	ForwardedFrom string
	ForwardedText string
	MessageText   string
	Text          string
	Reply         bool
	Attachments   int
	Notes         []string

	chatTitle func() string
}

func (d MessageData) ChatTitle() string {
	if d.chatTitle == nil {
		return ""
	}
	return d.chatTitle()
}

type EventData struct {
	Time      string
	Timestamp int64
	ChatID    int
	Text      string

	chatTitle func() string
}

func (d EventData) ChatTitle() string {
	if d.chatTitle == nil {
		return ""
	}
	return d.chatTitle()
}

type EventTextData struct {
	Actor string
	User  string
	Users string
	Count int
	Title string
}

type Formatter struct {
	location          *time.Location
	timeFormat        string
	listSeparator     string
	listLastSeparator string
	noteOnly          bool

	message         *template.Template
	event           *template.Template
	eventJoin       *template.Template
	eventAdd        *template.Template
	eventRemove     *template.Template
	eventLeave      *template.Template
	eventCreate     *template.Template
	eventRename     *template.Template
	eventPhoto      *template.Template
	eventPin        *template.Template
	sticker         *template.Template
	voice           *template.Template
	videoNote       *template.Template
	contact         *template.Template
	locationNote    *template.Template
	poll            *template.Template
	pollText        *template.Template
	music           *template.Template
	call            *template.Template
	linkNote        *template.Template
	storyReply      *template.Template
	unsupported     *template.Template
	deleted         *template.Template
	fileTooLarge    *template.Template
	sendFailed      *template.Template
	topicTitle      *template.Template
	disconnected    *template.Template
	reconnected     *template.Template
	sessionExpired  *template.Template
	sessionRestored *template.Template
}

func templateFuncs(loc *time.Location) template.FuncMap {
	return template.FuncMap{
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"trim":  strings.TrimSpace,
		"join": func(sep string, items []string) string {
			return strings.Join(items, sep)
		},
		"replace": func(old, new, s string) string {
			return strings.ReplaceAll(s, old, new)
		},
		"formatTime": func(layout string, timestamp int64) string {
			if timestamp == 0 {
				return ""
			}
			return time.Unix(timestamp, 0).In(loc).Format(layout)
		},
	}
}

func NewFormatter(cfg *MessageFormatConfig, loc *time.Location) (*Formatter, error) {
	if cfg == nil {
		cfg = &MessageFormatConfig{}
	}
	if loc == nil {
		loc = time.UTC
	}

	f := &Formatter{
		location:          loc,
		timeFormat:        valueOrDefault(cfg.TimeFormat, DefaultTimeFormat),
		listSeparator:     DefaultListSeparator,
		listLastSeparator: DefaultListLastSeparator,
	}
	if cfg.ListSeparator != nil {
		f.listSeparator = *cfg.ListSeparator
	}
	if cfg.ListLastSeparator != nil {
		f.listLastSeparator = *cfg.ListLastSeparator
	}

	funcs := templateFuncs(loc)
	targets := []struct {
		name     string
		value    string
		fallback string
		target   **template.Template
	}{
		{"message", cfg.Message, DefaultMessageTemplate, &f.message},
		{"event", cfg.Event, DefaultEventTemplate, &f.event},
		{"events.join", cfg.Events.Join, DefaultEventJoinTemplate, &f.eventJoin},
		{"events.add", cfg.Events.Add, DefaultEventAddTemplate, &f.eventAdd},
		{"events.remove", cfg.Events.Remove, DefaultEventRemoveTemplate, &f.eventRemove},
		{"events.leave", cfg.Events.Leave, DefaultEventLeaveTemplate, &f.eventLeave},
		{"events.create", cfg.Events.Create, DefaultEventCreateTemplate, &f.eventCreate},
		{"events.rename", cfg.Events.Rename, DefaultEventRenameTemplate, &f.eventRename},
		{"events.photo", cfg.Events.Photo, DefaultEventPhotoTemplate, &f.eventPhoto},
		{"events.pin", cfg.Events.Pin, DefaultEventPinTemplate, &f.eventPin},
		{"attachments.sticker", cfg.Attachments.Sticker, DefaultAttachmentStickerTemplate, &f.sticker},
		{"attachments.voice", cfg.Attachments.Voice, DefaultAttachmentVoiceTemplate, &f.voice},
		{"attachments.video_note", cfg.Attachments.VideoNote, DefaultAttachmentVideoNoteTemplate, &f.videoNote},
		{"attachments.contact", cfg.Attachments.Contact, DefaultAttachmentContactTemplate, &f.contact},
		{"attachments.location", cfg.Attachments.Location, DefaultAttachmentLocationTemplate, &f.locationNote},
		{"attachments.poll", cfg.Attachments.Poll, DefaultAttachmentPollTemplate, &f.poll},
		{"attachments.poll_text", cfg.Attachments.PollText, DefaultAttachmentPollTextTemplate, &f.pollText},
		{"attachments.music", cfg.Attachments.Music, DefaultAttachmentMusicTemplate, &f.music},
		{"attachments.call", cfg.Attachments.Call, DefaultAttachmentCallTemplate, &f.call},
		{"attachments.link", cfg.Attachments.Link, DefaultAttachmentLinkTemplate, &f.linkNote},
		{"attachments.story_reply", cfg.Attachments.StoryReply, DefaultAttachmentStoryReplyTemplate, &f.storyReply},
		{"attachments.unsupported", cfg.Attachments.Unsupported, DefaultAttachmentUnsupportedTemplate, &f.unsupported},
		{"deleted", cfg.Deleted, DefaultDeletedTemplate, &f.deleted},
		{"file_too_large", cfg.FileTooLarge, DefaultFileTooLargeTemplate, &f.fileTooLarge},
		{"send_failed", cfg.SendFailed, DefaultSendFailedTemplate, &f.sendFailed},
		{"topic_title", cfg.TopicTitle, DefaultTopicTitleTemplate, &f.topicTitle},
		{"debug.disconnected", cfg.Debug.Disconnected, DefaultDebugDisconnectedTemplate, &f.disconnected},
		{"debug.reconnected", cfg.Debug.Reconnected, DefaultDebugReconnectedTemplate, &f.reconnected},
		{"debug.session_expired", cfg.Debug.SessionExpired, DefaultDebugSessionExpiredTemplate, &f.sessionExpired},
		{"debug.session_restored", cfg.Debug.SessionRestored, DefaultDebugSessionRestoredTemplate, &f.sessionRestored},
	}

	for _, t := range targets {
		parsed, err := template.New(t.name).Funcs(funcs).Option("missingkey=zero").Parse(valueOrDefault(t.value, t.fallback))
		if err != nil {
			return nil, fmt.Errorf("invalid message_format.%s template: %w", t.name, err)
		}
		*t.target = parsed
	}

	return f, nil
}

func valueOrDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (f *Formatter) render(t *template.Template, data interface{}) string {
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		formatLog.Errorf("Failed to render message_format.%s template: %v", t.Name(), err)
		return ""
	}
	return buf.String()
}

func (f *Formatter) FormatTime(timestamp int64) string {
	if timestamp == 0 {
		return ""
	}
	return time.Unix(timestamp/1000, 0).In(f.location).Format(f.timeFormat)
}

func (f *Formatter) JoinList(items []string) string {
	if len(items) <= 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], f.listSeparator) + f.listLastSeparator + items[len(items)-1]
}

func (f *Formatter) Message(data MessageData) string {
	return f.render(f.message, data)
}

func (f *Formatter) Event(data EventData) string {
	return f.render(f.event, data)
}

func (f *Formatter) EventText(event string, data EventTextData) string {
	switch event {
	case "joinByLink":
		return f.render(f.eventJoin, data)
	case "add":
		return f.render(f.eventAdd, data)
	case "remove":
		return f.render(f.eventRemove, data)
	case "leave":
		return f.render(f.eventLeave, data)
	case "new":
		return f.render(f.eventCreate, data)
	case "title":
		return f.render(f.eventRename, data)
	case "icon":
		return f.render(f.eventPhoto, data)
	case "pin":
		return f.render(f.eventPin, data)
	}
	return ""
}

func (f *Formatter) Sticker() string {
	return f.render(f.sticker, struct{}{})
}

func (f *Formatter) Link(title, link string) string {
	if strings.TrimSpace(title) == "" {
		title = link
	}
	return f.render(f.linkNote, struct{ Title, URL string }{EscapeHTML(title), EscapeHTML(link)})
}

func (f *Formatter) DeletedMessage(timestamp int64) string {
	return f.render(f.deleted, struct {
		DeleteTime string
		Timestamp  int64
	}{f.FormatTime(timestamp), timestamp / 1000})
}

func (f *Formatter) FileTooLarge(size int64) string {
	return f.render(f.fileTooLarge, struct {
		Size  string
		Bytes int64
	}{FormatFileSize(size), size})
}

func (f *Formatter) SendFailed(err error) string {
	return f.render(f.sendFailed, struct{ Error string }{EscapeHTML(err.Error())})
}

func (f *Formatter) TopicTitle(title string, chatID int) string {
	result := strings.TrimSpace(f.render(f.topicTitle, struct {
		Title  string
		ChatID int
	}{title, chatID}))
	if result == "" {
		return title
	}
	return result
}

func (f *Formatter) Disconnected(reason string) string {
	return f.render(f.disconnected, struct{ Reason string }{reason})
}

func (f *Formatter) Reconnected() string {
	return f.render(f.reconnected, struct{}{})
}

func (f *Formatter) SessionExpired(err error) string {
	return f.render(f.sessionExpired, struct{ Error string }{err.Error()})
}

func (f *Formatter) SessionRestored() string {
	return f.render(f.sessionRestored, struct{}{})
}

func EscapeHTML(text string) string {
	return html.EscapeString(text)
}

func NewMessageData(f *Formatter, timestamp int64, chatTitle func() string) MessageData {
	return MessageData{
		Time:      f.FormatTime(timestamp),
		Timestamp: timestamp / 1000,
		chatTitle: chatTitle,
	}
}

func NewEventData(f *Formatter, timestamp int64, chatID int, text string, chatTitle func() string) EventData {
	return EventData{
		Time:      f.FormatTime(timestamp),
		Timestamp: timestamp / 1000,
		ChatID:    chatID,
		Text:      text,
		chatTitle: chatTitle,
	}
}
