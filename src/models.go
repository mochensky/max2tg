package src

import (
	"time"
)

type Me struct {
	ID               int                    `json:"id"`
	FirstName        string                 `json:"first_name"`
	LastName         string                 `json:"last_name"`
	Name             string                 `json:"name"`
	NameType         string                 `json:"name_type"`
	Phone            int                    `json:"phone"`
	AccountStatus    int                    `json:"account_status"`
	UpdateTime       *int64                 `json:"update_time,omitempty"`
	Options          []string               `json:"options,omitempty"`
	ProfileOptions   []string               `json:"profile_options,omitempty"`
	VideoChatHistory bool                   `json:"video_chat_history,omitempty"`
	ChatMarker       int                    `json:"chat_marker,omitempty"`
	Time             *int64                 `json:"time,omitempty"`
	Presence         map[string]interface{} `json:"presence,omitempty"`
	Config           map[string]interface{} `json:"config,omitempty"`
}

type Contact struct {
	ID            int      `json:"id"`
	FirstName     string   `json:"first_name"`
	LastName      string   `json:"last_name"`
	AccountStatus int      `json:"account_status"`
	UpdateTime    *int64   `json:"update_time,omitempty"`
	Options       []string `json:"options,omitempty"`
	BaseURL       *string  `json:"base_url,omitempty"`
	BaseRawURL    *string  `json:"base_raw_url,omitempty"`
	PhotoID       *int     `json:"photo_id,omitempty"`
	Link          *string  `json:"link,omitempty"`
	Gender        *int     `json:"gender,omitempty"`
	Description   *string  `json:"description,omitempty"`
	WebApp        *string  `json:"web_app,omitempty"`
}

type Attachment struct {
	Type AttachmentType `json:"type"`

	PreviewData *string `json:"preview_data,omitempty"`
	MP4URL      string  `json:"mp4_url,omitempty"`
	BaseURL     string  `json:"base_url,omitempty"`
	PhotoToken  string  `json:"photo_token,omitempty"`
	PhotoID     int     `json:"photo_id,omitempty"`
	Width       *int    `json:"width,omitempty"`
	Height      *int    `json:"height,omitempty"`

	VideoID   int    `json:"video_id,omitempty"`
	VideoType int    `json:"video_type,omitempty"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Duration  *int   `json:"duration,omitempty"`

	FileName string  `json:"file_name,omitempty"`
	FileSize int     `json:"file_size,omitempty"`
	FileID   int     `json:"file_id,omitempty"`
	Token    string  `json:"token,omitempty"`
	MimeType *string `json:"mime_type,omitempty"`

	AudioID             int    `json:"audio_id,omitempty"`
	AudioURL            string `json:"url,omitempty"`
	AudioToken          string `json:"audio_token,omitempty"`
	AudioDuration       *int   `json:"audio_duration,omitempty"`
	TranscriptionStatus string `json:"transcription_status,omitempty"`

	Event   string `json:"event,omitempty"`
	UserIDs []int  `json:"user_ids,omitempty"`
	UserID  *int   `json:"user_id,omitempty"`
	Message string `json:"message,omitempty"`

	StickerID    int            `json:"sticker_id,omitempty"`
	AnimationURL string         `json:"animation_url,omitempty"`
	URL          string         `json:"link,omitempty"`
	Title        string         `json:"title,omitempty"`
	Artist       string         `json:"artist,omitempty"`
	FirstName    string         `json:"first_name,omitempty"`
	LastName     string         `json:"last_name,omitempty"`
	Phone        string         `json:"phone,omitempty"`
	VCard        string         `json:"vcard,omitempty"`
	Latitude     float64        `json:"latitude,omitempty"`
	Longitude    float64        `json:"longitude,omitempty"`
	Answers      []string       `json:"answers,omitempty"`
	Buttons      [][]LinkButton `json:"buttons,omitempty"`
	PollSettings int            `json:"poll_settings,omitempty"`
	CallType     string         `json:"call_type,omitempty"`
	HangupType   string         `json:"hangup_type,omitempty"`
}

type Channel struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	Link       *string `json:"link,omitempty"`
	AccessType *string `json:"access_type,omitempty"`
	IconURL    *string `json:"icon_url,omitempty"`
}

type ForwardedMessage struct {
	ID                int                      `json:"id"`
	Text              string                   `json:"text"`
	SenderID          *int                     `json:"sender_id,omitempty"`
	Channel           *Channel                 `json:"channel,omitempty"`
	FormattedHTMLText *string                  `json:"formatted_html_text,omitempty"`
	Time              *int64                   `json:"time,omitempty"`
	Type              *string                  `json:"type,omitempty"`
	Status            MessageStatus            `json:"status"`
	Attaches          []Attachment             `json:"attaches,omitempty"`
	Link              map[string]interface{}   `json:"link,omitempty"`
	Elements          []map[string]interface{} `json:"elements,omitempty"`
	CID               *int                     `json:"cid,omitempty"`
}

type Message struct {
	ID                int                      `json:"id"`
	ChatID            int                      `json:"chat_id"`
	SenderID          int                      `json:"sender_id"`
	Text              string                   `json:"text"`
	FormattedHTMLText *string                  `json:"formatted_html_text,omitempty"`
	Time              *int64                   `json:"time,omitempty"`
	UpdateTime        *int64                   `json:"update_time,omitempty"`
	Type              *string                  `json:"type,omitempty"`
	Status            MessageStatus            `json:"status"`
	Attaches          []Attachment             `json:"attaches,omitempty"`
	Link              map[string]interface{}   `json:"link,omitempty"`
	ReactionInfo      map[string]interface{}   `json:"reaction_info,omitempty"`
	Elements          []map[string]interface{} `json:"elements,omitempty"`
	CID               *int                     `json:"cid,omitempty"`
	ForwardedMessage  *ForwardedMessage        `json:"forwarded_message,omitempty"`
}

type Chat struct {
	ID           int         `json:"id"`
	Title        string      `json:"title"`
	Type         ChatType    `json:"type"`
	Status       string      `json:"status"`
	Participants map[int]int `json:"participants"`
	LastMessage  *Message    `json:"last_message,omitempty"`
	Created      *int64      `json:"created,omitempty"`
	Modified     *int64      `json:"modified,omitempty"`
	JoinTime     *int64      `json:"join_time,omitempty"`
	Owner        *int        `json:"owner,omitempty"`
}

type ProxyConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

type BotConfig struct {
	Name             string `yaml:"name"`
	Token            string `yaml:"token"`
	APIURL           string `yaml:"api_url"`
	FileSizeLimitMB  int    `yaml:"file_size_limit_mb"`
	PhotoSizeLimitMB int    `yaml:"photo_size_limit_mb"`
	Proxy            string `yaml:"proxy"`

	ProxyConfig *ProxyConfig `yaml:"-"`
}

type TelegramToMaxConfig struct {
	Enabled      bool    `yaml:"enabled"`
	AllowedUsers []int64 `yaml:"allowed_users"`
	Typing       bool    `yaml:"typing"`
	ShowOnline   bool    `yaml:"show_online"`
}

type AppConfig struct {
	Path     string
	Global   *Config
	Bots     []*BotConfig
	Accounts []*Config
}

type UserAgentConfig struct {
	AutoUpdate      *bool  `yaml:"auto_update"`
	UserAgent       string `yaml:"user_agent"`
	SecChUA         string `yaml:"sec_ch_ua"`
	SecChUAPlatform string `yaml:"sec_ch_ua_platform"`
	AcceptLanguage  string `yaml:"accept_language"`
	Locale          string `yaml:"locale"`
	DeviceLocale    string `yaml:"device_locale"`
	OSVersion       string `yaml:"os_version"`
	DeviceName      string `yaml:"device_name"`
	AppVersion      string `yaml:"app_version"`
	Screen          string `yaml:"screen"`
	Timezone        string `yaml:"timezone"`
}

type ChatRoute struct {
	MaxChatID       int   `yaml:"max_chat_id"`
	TelegramChatID  int64 `yaml:"telegram_chat_id"`
	TelegramTopicID int   `yaml:"telegram_topic_id"`
}

type Config struct {
	Path string `yaml:"-"`

	Name          string `yaml:"name"`
	Token         string `yaml:"token"`
	DeviceID      string `yaml:"device_id"`
	Bot           string `yaml:"bot"`
	Proxy         string `yaml:"proxy"`
	TGDebugUserID int64  `yaml:"debug_user_id"`

	TGToken              string       `yaml:"-"`
	TelegramAPIURL       string       `yaml:"-"`
	TelegramFileLimitMB  int          `yaml:"-"`
	TelegramPhotoLimitMB int          `yaml:"-"`
	MaxProxy             *ProxyConfig `yaml:"-"`
	TelegramProxy        *ProxyConfig `yaml:"-"`

	Log LogConfig `yaml:"log"`

	EnvPath      string `yaml:"env_path"`
	DBPath       string `yaml:"db_path"`
	DownloadPath string `yaml:"download_path"`
	SaveMedia    bool   `yaml:"save_media"`

	DownloadMaxAge          time.Duration `yaml:"download_max_age"`
	DownloadMaxSizeMB       int           `yaml:"download_max_size_mb"`
	DownloadCleanupInterval time.Duration `yaml:"download_cleanup_interval"`

	Timezone                  string `yaml:"timezone"`
	SyncHistoryDepth          int    `yaml:"sync_history_depth"`
	SaveDeleted               bool   `yaml:"save_deleted"`
	TruncateLongMessages      bool   `yaml:"truncate_long_messages"`
	SplitLongMessages         bool   `yaml:"split_long_messages"`
	AttachmentsWithoutCaption string `yaml:"attachments_without_caption"`

	AutoTopicsChatID int64       `yaml:"auto_topics_chat_id"`
	ChatRoutes       []ChatRoute `yaml:"chats"`

	MaxRetries     int           `yaml:"max_retries"`
	BaseRetryDelay time.Duration `yaml:"base_retry_delay"`

	MediaDownloadMaxRetries int           `yaml:"media_download_max_retries"`
	MediaDownloadRetryDelay time.Duration `yaml:"media_download_retry_delay"`

	PingTimeout       time.Duration `yaml:"ping_timeout"`
	AuthRetryInterval time.Duration `yaml:"auth_retry_interval"`
	ClientEmulation   bool          `yaml:"client_emulation"`
	GhostMode         bool          `yaml:"ghost_mode"`
	ReadMessages      bool          `yaml:"read_messages"`
	ReadMessagesDelay time.Duration `yaml:"read_messages_delay"`

	TelegramToMax TelegramToMaxConfig `yaml:"telegram_to_max"`

	MessageFormat *MessageFormatConfig `yaml:"message_format"`
	Formatter     *Formatter           `yaml:"-"`

	UserAgent    *UserAgentConfig `yaml:"user_agent"`
	VideoHeaders string           `yaml:"video_headers"`
	AudioHeaders string           `yaml:"audio_headers"`
	PhotoHeaders string           `yaml:"photo_headers"`
	FileHeaders  string           `yaml:"file_headers"`
}

func (a *AppConfig) Bot(name string) *BotConfig {
	for _, bot := range a.Bots {
		if bot.Name == name {
			return bot
		}
	}
	return nil
}

func (c *Config) Logger(module string) *Logger {
	return NewLogger(module).WithAccount(c.Name)
}

func (c *Config) GetTelegramFileSizeLimit() int64 {
	return int64(c.TelegramFileLimitMB) * 1024 * 1024
}

func (c *Config) GetTelegramPhotoSizeLimit() int64 {
	return int64(c.TelegramPhotoLimitMB) * 1024 * 1024
}

func (c *Config) GetTimezone() *time.Location {
	loc, _ := time.LoadLocation(c.Timezone)
	return loc
}
