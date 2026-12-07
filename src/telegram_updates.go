package src

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	telegramPollTimeout    = 50
	telegramPollRetryDelay = 5 * time.Second
	mediaGroupWaitTime     = 1500 * time.Millisecond
)

type TelegramUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type TelegramChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type TelegramEntity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	URL    string `json:"url"`
}

type TelegramPhotoSize struct {
	FileID   string `json:"file_id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileSize int64  `json:"file_size"`
}

type TelegramFile struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

type TelegramMedia struct {
	Kind        string
	FileID      string
	Name        string
	ContentType string
	Size        int64
}

type TelegramMessage struct {
	MessageID       int              `json:"message_id"`
	MessageThreadID int              `json:"message_thread_id"`
	IsTopicMessage  bool             `json:"is_topic_message"`
	From            *TelegramUser    `json:"from"`
	Chat            TelegramChat     `json:"chat"`
	Date            int64            `json:"date"`
	Text            string           `json:"text"`
	Caption         string           `json:"caption"`
	Entities        []TelegramEntity `json:"entities"`
	CaptionEntities []TelegramEntity `json:"caption_entities"`
	ReplyToMessage  *TelegramMessage `json:"reply_to_message"`
	EditDate        int64            `json:"edit_date"`
	MediaGroupID    string           `json:"media_group_id"`

	Photo     []TelegramPhotoSize `json:"photo"`
	Video     *TelegramFile       `json:"video"`
	Animation *TelegramFile       `json:"animation"`
	VideoNote *TelegramFile       `json:"video_note"`
	Document  *TelegramFile       `json:"document"`
	Audio     *TelegramFile       `json:"audio"`
	Voice     *TelegramFile       `json:"voice"`
	Sticker   *TelegramFile       `json:"sticker"`
}

func telegramMediaFile(kind string, file *TelegramFile, name, contentType string) *TelegramMedia {
	media := &TelegramMedia{
		Kind:        kind,
		FileID:      file.FileID,
		Name:        valueOrDefault(file.FileName, name),
		ContentType: valueOrDefault(file.MimeType, contentType),
		Size:        file.FileSize,
	}
	return media
}

func (m *TelegramMessage) Media() *TelegramMedia {
	switch {
	case len(m.Photo) > 0:
		largest := m.Photo[0]
		for _, size := range m.Photo {
			if size.Width*size.Height > largest.Width*largest.Height {
				largest = size
			}
		}
		return &TelegramMedia{Kind: "PHOTO", FileID: largest.FileID, Name: "photo.jpg", ContentType: "image/jpeg", Size: largest.FileSize}
	case m.Video != nil:
		return telegramMediaFile("VIDEO", m.Video, "video.mp4", "video/mp4")
	case m.Animation != nil:
		return telegramMediaFile("VIDEO", m.Animation, "animation.mp4", "video/mp4")
	case m.VideoNote != nil:
		return telegramMediaFile("VIDEO", m.VideoNote, "video_note.mp4", "video/mp4")
	case m.Document != nil:
		return telegramMediaFile("FILE", m.Document, "file", "application/octet-stream")
	case m.Audio != nil:
		return telegramMediaFile("FILE", m.Audio, "audio.mp3", "audio/mpeg")
	case m.Voice != nil:
		return telegramMediaFile("FILE", m.Voice, "voice.ogg", "audio/ogg")
	}
	return nil
}

func (m *TelegramMessage) TopicID() int {
	if m.IsTopicMessage {
		return m.MessageThreadID
	}
	return 0
}

func (m *TelegramMessage) Content() (string, []TelegramEntity) {
	if m.Text != "" {
		return m.Text, m.Entities
	}
	return m.Caption, m.CaptionEntities
}

func (m *TelegramMessage) ReplyTo() *TelegramMessage {
	reply := m.ReplyToMessage
	if reply == nil || (m.IsTopicMessage && reply.MessageID == m.MessageThreadID) {
		return nil
	}
	return reply
}

type TelegramUpdate struct {
	UpdateID      int              `json:"update_id"`
	Message       *TelegramMessage `json:"message"`
	EditedMessage *TelegramMessage `json:"edited_message"`
}

type TelegramJob struct {
	Messages []*TelegramMessage
	Edited   bool
	Route    ChatRoute
}

type TelegramPoller struct {
	bot        *BotConfig
	httpClient *http.Client
	bridges    []*Bridge
	groups     map[string]*TelegramJob
	groupsMu   sync.Mutex
	log        *Logger
}

func NewTelegramPoller(bot *BotConfig) *TelegramPoller {
	log := NewLogger("telegram").WithAccount("bot " + bot.Name)
	timeout := (telegramPollTimeout + 15) * time.Second
	httpClient, err := BuildHTTPClientWithProxy(bot.ProxyConfig, timeout)
	if err != nil {
		log.Warnf("Failed to configure Telegram proxy, using direct connection: %v", err)
		httpClient = &http.Client{Timeout: timeout}
	}
	return &TelegramPoller{
		bot:        bot,
		httpClient: httpClient,
		groups:     map[string]*TelegramJob{},
		log:        log,
	}
}

func (p *TelegramPoller) Add(bridge *Bridge) {
	p.bridges = append(p.bridges, bridge)
}

func (p *TelegramPoller) Run() {
	defer func() {
		if r := recover(); r != nil {
			p.log.Errorf("PANIC in Telegram polling: %v", r)
		}
	}()

	p.log.Infof("Receiving messages from Telegram for %d account(s)", len(p.bridges))

	offset := 0
	for {
		updates, err := p.getUpdates(offset)
		if err != nil {
			p.log.Warnf("Failed to get updates from Telegram: %v, retrying in %v", err, telegramPollRetryDelay)
			time.Sleep(telegramPollRetryDelay)
			continue
		}
		for _, update := range updates {
			if update.UpdateID >= offset {
				offset = update.UpdateID + 1
			}
			p.dispatch(update)
		}
	}
}

func (p *TelegramPoller) getUpdates(offset int) ([]TelegramUpdate, error) {
	payload := map[string]interface{}{
		"offset":          offset,
		"timeout":         telegramPollTimeout,
		"allowed_updates": []string{"message", "edited_message"},
	}
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Post(fmt.Sprintf("%s/bot%s/getUpdates", p.bot.APIURL, p.bot.Token), "application/json", bytes.NewReader(jsonData))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result struct {
		OK          bool             `json:"ok"`
		Description string           `json:"description"`
		Result      []TelegramUpdate `json:"result"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response (HTTP %d): %w", resp.StatusCode, err)
	}
	if !result.OK {
		if resp.StatusCode == http.StatusConflict {
			return nil, fmt.Errorf("%s (the bot is used by another program or has a webhook)", result.Description)
		}
		return nil, fmt.Errorf("telegram API error: %s", result.Description)
	}
	return result.Result, nil
}

func (p *TelegramPoller) findBridge(message *TelegramMessage) (*Bridge, *ChatRoute) {
	for _, bridge := range p.bridges {
		if route := bridge.sender.FindTelegramRoute(message.Chat.ID, message.TopicID()); route != nil {
			return bridge, route
		}
	}
	return nil, nil
}

func (p *TelegramPoller) dispatch(update TelegramUpdate) {
	message, edited := update.Message, false
	if message == nil {
		message, edited = update.EditedMessage, true
	}
	if message == nil || message.From == nil || message.From.IsBot {
		return
	}

	bridge, route := p.findBridge(message)
	if bridge == nil {
		p.log.Debugf("No route for Telegram chat %d (topic %d), skipping message %d", message.Chat.ID, message.TopicID(), message.MessageID)
		return
	}

	if message.MediaGroupID == "" || edited {
		bridge.EnqueueTelegram(&TelegramJob{Messages: []*TelegramMessage{message}, Edited: edited, Route: *route})
		return
	}

	p.groupsMu.Lock()
	defer p.groupsMu.Unlock()
	if job, ok := p.groups[message.MediaGroupID]; ok {
		job.Messages = append(job.Messages, message)
		return
	}
	job := &TelegramJob{Messages: []*TelegramMessage{message}, Route: *route}
	p.groups[message.MediaGroupID] = job
	time.AfterFunc(mediaGroupWaitTime, func() {
		p.groupsMu.Lock()
		delete(p.groups, message.MediaGroupID)
		p.groupsMu.Unlock()
		bridge.EnqueueTelegram(job)
	})
}
