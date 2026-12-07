package src

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

const (
	AppName    = "max2tg"
	AppVersion = "1.5.0"

	DefaultEnvPath = "data/.env"
	DefaultDBPath  = "data/database.db"
	DefaultLogPath = "data/logs"

	DefaultLogLevel      = "info"
	DefaultLogTimeFormat = "02.01.2006 15:04:05"
	DefaultLogFormat     = "text"
	DefaultLogMaxSizeMB  = 50
	DefaultLogMaxFiles   = 30
	DefaultLogMaxAge     = 0 * time.Second
	DefaultDownloadPath  = "data/downloads"

	DefaultSaveMedia = false

	DefaultTelegramAPIURL       = "https://api.telegram.org"
	DefaultTelegramFileLimitMB  = 50
	DefaultTelegramPhotoLimitMB = 10

	DefaultAutoTopicsChatID = 0

	DefaultDownloadMaxAge          = 0 * time.Second
	DefaultDownloadMaxSizeMB       = 0
	DefaultDownloadCleanupInterval = 1 * time.Hour

	DefaultTimezone             = "Europe/Moscow"
	DefaultSyncHistoryDepth     = 30
	DefaultSaveDeleted          = true
	DefaultTruncateLongMessages = true

	DefaultMaxRetries     = 5
	DefaultBaseRetryDelay = 1 * time.Second

	DefaultMediaDownloadMaxRetries = 5
	DefaultMediaDownloadRetryDelay = 1 * time.Second

	DefaultPingTimeout       = 90 * time.Second
	DefaultAuthRetryInterval = 5 * time.Minute
	DefaultClientEmulation   = false
	DefaultGhostMode         = false
	DefaultReadMessages      = false
	DefaultReadMessagesDelay = 2 * time.Second

	DefaultUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 YaBrowser/26.11.2.1267 Safari/537.36"
	DefaultSecChUA         = `"Chromium";v="158", "Not.A/Brand";v="24", "YaBrowser";v="26.11", "Yowser";v="2.5"`
	DefaultSecChUAPlatform = `"Windows"`
	DefaultAcceptLanguage  = "ru,en;q=0.9"
	DefaultLocale          = "ru"
	DefaultDeviceLocale    = "ru"
	DefaultOSVersion       = "Windows"
	DefaultDeviceName      = "Yandex Browser 26.11.2.1267"
	DefaultUAAppVersion    = "26.12.1"
	DefaultScreen          = "1080x1920 1.0x"
	DefaultUATimezone      = "Europe/Moscow"

	DefaultVideoHeaders = `Accept: */*
Accept-Encoding: identity
Connection: keep-alive
Range: bytes=0-
Referer: https://web.max.ru/
Sec-Fetch-Dest: video
Sec-Fetch-Mode: no-cors
Sec-Fetch-Site: cross-site
Sec-Fetch-Storage-Access: none`

	DefaultAudioHeaders = `Accept: */*
Accept-Encoding: identity
Connection: keep-alive
Range: bytes=0-
Referer: https://web.max.ru/
Sec-Fetch-Dest: audio
Sec-Fetch-Mode: no-cors
Sec-Fetch-Site: cross-site
Sec-Fetch-Storage-Access: none`

	DefaultPhotoHeaders = `Accept: image/jxl,image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8
Connection: keep-alive
Referer: https://web.max.ru/
Sec-Fetch-Dest: image
Sec-Fetch-Mode: no-cors
Sec-Fetch-Site: cross-site
Sec-Fetch-Storage-Access: none`

	DefaultFileHeaders = `Accept: */*
Connection: keep-alive
Origin: https://web.max.ru
Referer: https://web.max.ru/
Sec-Fetch-Dest: empty
Sec-Fetch-Mode: cors
Sec-Fetch-Site: cross-site`
)

var legacyDefaults = map[string][]string{
	"user_agent": {
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 YaBrowser/26.3.0.0 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 YaBrowser/26.3.3.886 Safari/537.36",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/153.0.0.0 YaBrowser/26.8.3.1016 Safari/537.36",
	},
	"app_version": {"26.4.3", "26.4.7", "26.5.8", "26.9.9"},
	"device_name": {"YandexBrowser"},
	"screen":      {"1920x1080 1.0x"},
	"video_headers": {`Accept: video/webm,video/ogg,video/*;q=0.9,application/ogg;q=0.7,audio/*;q=0.6,*/*;q=0.5
Accept-Language: ru-RU,ru;q=0.5
Range: bytes=0-
Connection: keep-alive
Referer: https://web.max.ru/
Cookie: tstc=p
Sec-Fetch-Dest: video
Sec-Fetch-Mode: no-cors
Sec-Fetch-Site: cross-site
DNT: 1
Sec-GPC: 1
Accept-Encoding: identity
Priority: u=4
Pragma: no-cache
Cache-Control: no-cache`},
	"audio_headers": {`Accept: audio/webm,audio/ogg,audio/wav,audio/*;q=0.9,application/ogg;q=0.7,video/*;q=0.6,*/*;q=0.5
Accept-Language: ru-RU,ru;q=0.9
Range: bytes=0-
Sec-Fetch-Storage-Access: none
Connection: keep-alive
Referer: https://web.max.ru/
Sec-Fetch-Dest: audio
Sec-Fetch-Mode: no-cors
Sec-Fetch-Site: cross-site
DNT: 1
Sec-GPC: 1
Accept-Encoding: identity
Priority: u=4
Pragma: no-cache
Cache-Control: no-cache`},
}

var DefaultConfig = &Config{
	Token:    "",
	DeviceID: "",

	EnvPath:                 DefaultEnvPath,
	DBPath:                  DefaultDBPath,
	DownloadPath:            DefaultDownloadPath,
	SaveMedia:               DefaultSaveMedia,
	TelegramAPIURL:          DefaultTelegramAPIURL,
	TelegramFileLimitMB:     DefaultTelegramFileLimitMB,
	TelegramPhotoLimitMB:    DefaultTelegramPhotoLimitMB,
	DownloadMaxAge:          DefaultDownloadMaxAge,
	DownloadMaxSizeMB:       DefaultDownloadMaxSizeMB,
	DownloadCleanupInterval: DefaultDownloadCleanupInterval,
	Timezone:                DefaultTimezone,
	SyncHistoryDepth:        DefaultSyncHistoryDepth,
	SaveDeleted:             DefaultSaveDeleted,
	TruncateLongMessages:    DefaultTruncateLongMessages,
	MaxRetries:              DefaultMaxRetries,
	BaseRetryDelay:          DefaultBaseRetryDelay,
	MediaDownloadMaxRetries: DefaultMediaDownloadMaxRetries,
	MediaDownloadRetryDelay: DefaultMediaDownloadRetryDelay,
	PingTimeout:             DefaultPingTimeout,
	AuthRetryInterval:       DefaultAuthRetryInterval,
	ClientEmulation:         DefaultClientEmulation,
	GhostMode:               DefaultGhostMode,
	ReadMessages:            DefaultReadMessages,
	ReadMessagesDelay:       DefaultReadMessagesDelay,
	VideoHeaders:            DefaultVideoHeaders,
	AudioHeaders:            DefaultAudioHeaders,
	PhotoHeaders:            DefaultPhotoHeaders,
	FileHeaders:             DefaultFileHeaders,
	UserAgent:               defaultUserAgentConfig(),
}

func defaultUserAgentConfig() *UserAgentConfig {
	return &UserAgentConfig{
		UserAgent:       DefaultUserAgent,
		SecChUA:         DefaultSecChUA,
		SecChUAPlatform: DefaultSecChUAPlatform,
		AcceptLanguage:  DefaultAcceptLanguage,
		Locale:          DefaultLocale,
		DeviceLocale:    DefaultDeviceLocale,
		OSVersion:       DefaultOSVersion,
		DeviceName:      DefaultDeviceName,
		AppVersion:      DefaultUAAppVersion,
		Screen:          DefaultScreen,
		Timezone:        DefaultUATimezone,
	}
}

func LoadConfig(configPath string) (*Config, error) {
	cfg := &Config{Path: configPath}

	if _, err := os.Stat(configPath); err == nil {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse config file: %w", err)
		}
	} else if os.IsNotExist(err) {
		if err := CreateDefaultConfig(configPath); err != nil {
			return nil, fmt.Errorf("failed to create default config: %w", err)
		}
		data, err := os.ReadFile(configPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read newly created config: %w", err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse newly created config: %w", err)
		}
		fmt.Printf("Created default config at %s\n", configPath)
	} else {
		return nil, fmt.Errorf("error checking config file: %w", err)
	}

	if cfg.EnvPath == "" {
		cfg.EnvPath = DefaultEnvPath
	}
	envPath := cfg.EnvPath
	if _, err := os.Stat(envPath); err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(envPath), 0755); err != nil {
				return nil, fmt.Errorf("failed to create directory for .env file: %w", err)
			}
			envContent := `MAX_TOKEN=your_max_token_here
MAX_DEVICE_ID=your_device_id_here
TG_TOKEN=your_telegram_bot_token_here
TG_DEBUG_USER_ID=your_telegram_user_id_for_debug_messages
`
			if err := os.WriteFile(envPath, []byte(envContent), 0644); err != nil {
				return nil, fmt.Errorf("failed to create .env file: %w", err)
			}
			return nil, fmt.Errorf("created .env file at %s, please fill in your credentials", envPath)
		}
		return nil, fmt.Errorf("error checking .env file: %w", err)
	}

	if err := godotenv.Load(envPath); err != nil {
		fmt.Printf("Warning: .env file found but could not be loaded: %v\n", err)
	}

	if token := os.Getenv("MAX_TOKEN"); token != "" {
		cfg.Token = token
	}
	if deviceID := os.Getenv("MAX_DEVICE_ID"); deviceID != "" {
		cfg.DeviceID = deviceID
	}
	if tgToken := os.Getenv("TG_TOKEN"); tgToken != "" {
		cfg.TGToken = tgToken
	}
	if tgDebugUserID := os.Getenv("TG_DEBUG_USER_ID"); tgDebugUserID != "" {
		fmt.Sscanf(tgDebugUserID, "%d", &cfg.TGDebugUserID)
	}

	if err := validateConfig(cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	if cfg.MediaDownloadMaxRetries == 0 {
		cfg.MediaDownloadMaxRetries = DefaultMediaDownloadMaxRetries
	}
	if cfg.MediaDownloadRetryDelay == 0 {
		cfg.MediaDownloadRetryDelay = DefaultMediaDownloadRetryDelay
	}
	if cfg.DownloadCleanupInterval <= 0 {
		cfg.DownloadCleanupInterval = DefaultDownloadCleanupInterval
	}
	cfg.TelegramAPIURL = strings.TrimRight(strings.TrimSpace(cfg.TelegramAPIURL), "/")
	if cfg.TelegramAPIURL == "" {
		cfg.TelegramAPIURL = DefaultTelegramAPIURL
	}
	if cfg.TelegramFileLimitMB <= 0 {
		cfg.TelegramFileLimitMB = DefaultTelegramFileLimitMB
	}
	if cfg.TelegramPhotoLimitMB <= 0 {
		cfg.TelegramPhotoLimitMB = DefaultTelegramPhotoLimitMB
	}
	if cfg.PingTimeout <= 0 {
		cfg.PingTimeout = DefaultPingTimeout
	}
	if cfg.AuthRetryInterval <= 0 {
		cfg.AuthRetryInterval = DefaultAuthRetryInterval
	}
	if cfg.ReadMessagesDelay < 0 {
		cfg.ReadMessagesDelay = 0
	}

	applyUserAgentDefaults(cfg)

	formatter, err := NewFormatter(cfg.MessageFormat, cfg.GetTimezone())
	if err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}
	cfg.Formatter = formatter

	if err := ensureDirs(cfg); err != nil {
		return nil, fmt.Errorf("failed to create directories: %w", err)
	}

	return cfg, nil
}

func isLegacyDefault(key, value string) bool {
	normalized := normalizeMultiline(value)
	for _, legacy := range legacyDefaults[key] {
		if normalizeMultiline(legacy) == normalized {
			return true
		}
	}
	return false
}

func normalizeMultiline(value string) string {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			result = append(result, line)
		}
	}
	return strings.Join(result, "\n")
}

func upgradeValue(key string, value *string, fallback string) {
	if strings.TrimSpace(*value) == "" {
		*value = fallback
		return
	}
	if isLegacyDefault(key, *value) {
		fmt.Printf("Outdated default value of %s in config was replaced with the current default\n", key)
		*value = fallback
	}
}

func applyUserAgentDefaults(cfg *Config) {
	if cfg.UserAgent == nil {
		cfg.UserAgent = defaultUserAgentConfig()
	}
	ua := cfg.UserAgent
	defaults := defaultUserAgentConfig()

	upgradeValue("user_agent", &ua.UserAgent, defaults.UserAgent)
	upgradeValue("app_version", &ua.AppVersion, defaults.AppVersion)
	upgradeValue("device_name", &ua.DeviceName, deviceNameFromUserAgent(ua.UserAgent))
	upgradeValue("screen", &ua.Screen, defaults.Screen)
	upgradeValue("os_version", &ua.OSVersion, defaults.OSVersion)
	upgradeValue("locale", &ua.Locale, defaults.Locale)
	upgradeValue("device_locale", &ua.DeviceLocale, defaults.DeviceLocale)
	upgradeValue("timezone", &ua.Timezone, defaults.Timezone)
	upgradeValue("accept_language", &ua.AcceptLanguage, defaults.AcceptLanguage)
	if ua.UserAgent == DefaultUserAgent {
		upgradeValue("sec_ch_ua", &ua.SecChUA, defaults.SecChUA)
		upgradeValue("sec_ch_ua_platform", &ua.SecChUAPlatform, defaults.SecChUAPlatform)
	}

	upgradeValue("video_headers", &cfg.VideoHeaders, DefaultVideoHeaders)
	upgradeValue("audio_headers", &cfg.AudioHeaders, DefaultAudioHeaders)
	upgradeValue("photo_headers", &cfg.PhotoHeaders, DefaultPhotoHeaders)
	upgradeValue("file_headers", &cfg.FileHeaders, DefaultFileHeaders)
}

func deviceNameFromUserAgent(userAgent string) string {
	browsers := []struct{ name, marker string }{
		{"Opera", "OPR/"},
		{"Yandex Browser", "YaBrowser/"},
		{"Microsoft Edge", "Edg/"},
		{"Firefox", "Firefox/"},
		{"Google Chrome", "Chrome/"},
	}
	for _, browser := range browsers {
		if i := strings.Index(userAgent, browser.marker); i != -1 {
			version := userAgent[i+len(browser.marker):]
			if end := strings.IndexFunc(version, func(r rune) bool { return (r < '0' || r > '9') && r != '.' }); end != -1 {
				version = version[:end]
			}
			if version != "" {
				return browser.name + " " + version
			}
		}
	}
	return DefaultDeviceName
}

func (c *Config) ReloadCredentials() error {
	values, err := godotenv.Read(c.EnvPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", c.EnvPath, err)
	}
	if token := strings.TrimSpace(values["MAX_TOKEN"]); token != "" && token != c.Token {
		c.Token = token
		c.Logger("max").Infof("MAX_TOKEN was updated from %s", c.EnvPath)
	}
	if deviceID := strings.TrimSpace(values["MAX_DEVICE_ID"]); deviceID != "" && deviceID != c.DeviceID {
		c.DeviceID = deviceID
		c.Logger("max").Infof("MAX_DEVICE_ID was updated from %s", c.EnvPath)
	}
	return nil
}

func validateConfig(cfg *Config) error {
	required := []struct {
		field, value, name string
	}{
		{"MAX_TOKEN", cfg.Token, "MAX_TOKEN"},
		{"MAX_DEVICE_ID", cfg.DeviceID, "MAX_DEVICE_ID"},
		{"TG_TOKEN", cfg.TGToken, "TG_TOKEN"},
	}

	for _, req := range required {
		if req.value == "" {
			return fmt.Errorf("missing required configuration: %s", req.name)
		}
	}

	if len(cfg.ChatRoutes) == 0 && cfg.AutoTopicsChatID == 0 {
		return fmt.Errorf("no chat routes configured: at least one route must be defined in config.yml 'chats' section or 'auto_topics_chat_id' must be set")
	}

	for i, route := range cfg.ChatRoutes {
		if route.TelegramChatID == 0 {
			return fmt.Errorf("invalid route at index %d: telegram_chat_id cannot be zero", i)
		}
	}

	return nil
}

func ensureDirs(cfg *Config) error {
	dirs := []string{
		filepath.Dir(cfg.DBPath),
		cfg.DownloadPath,
		filepath.Join(cfg.DownloadPath, "audio"),
		filepath.Join(cfg.DownloadPath, "files"),
		filepath.Join(cfg.DownloadPath, "images"),
		filepath.Join(cfg.DownloadPath, "videos"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	return nil
}

func yamlBlock(text, indent string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = indent + line
		}
	}
	return strings.Join(lines, "\n")
}

func yamlQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}

func CreateDefaultConfig(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	yamlContent := fmt.Sprintf(`# %s %s
# GitHub: https://github.com/mochensky/max2tg

# EN: paths to data
# RU: пути к данным
env_path: "%s"
db_path: "%s"
download_path: "%s"

# EN: logging
# level: minimal level of messages: trace, debug, info, warn, error or off
# modules: levels of separate modules, the rest of modules use level
#   app - startup, updates and versions, max - connection to MAX, protocol - all WebSocket frames (trace level),
#   telegram - Telegram Bot API, bridge - forwarding of messages, media - downloading of media
# console and file: outputs of logs, every output has its own level and format (text or json)
# max_size_mb: a new file is started when the current one exceeds this size, max_files and max_age: how many and how old files are kept (0 = no limit)
# RU: логирование
# level: минимальный уровень сообщений: trace, debug, info, warn, error или off
# modules: уровни отдельных модулей, остальные модули используют level
#   app - запуск, обновления и версии, max - подключение к MAX, protocol - все кадры WebSocket (уровень trace),
#   telegram - Telegram Bot API, bridge - пересылка сообщений, media - скачивание медиа
# console и file: куда пишутся логи, у каждого вывода свой уровень и формат (text или json)
# max_size_mb: при превышении этого размера начинается новый файл, max_files и max_age: сколько и каких по возрасту файлов хранить (0 = без ограничений)
log:
  path: "%s"
  level: %s
  time_format: "%s"
  modules:
    protocol: info
  console:
    enabled: true
    level: trace
    format: %s
    color: true
  file:
    enabled: true
    level: trace
    format: %s
    max_size_mb: %d
    max_files: %d
    max_age: %s

# EN: will media from MAX be saved to disk (download_path)? if false, media is streamed to Telegram without saving to disk
# RU: будут ли медиа из MAX сохраняться на диск (download_path)? если false, медиа потоково передаются в Telegram без сохранения на диск
save_media: %t

# EN: automatic cleanup of downloaded media (0 = disabled)
# download_max_age: files older than this will be deleted (e.g. 24h, 168h)
# download_max_size_mb: maximum size of the download folder in MB, the oldest files are deleted first
# download_cleanup_interval: how often the download folder is checked
# RU: автоматическая очистка скачанных медиа (0 = отключено)
# download_max_age: файлы старше этого значения будут удалены (например, 24h, 168h)
# download_max_size_mb: максимальный размер папки загрузок в МБ, в первую очередь удаляются самые старые файлы
# download_cleanup_interval: как часто проверяется папка загрузок
download_max_age: %s
download_max_size_mb: %d
download_cleanup_interval: %s

# EN: timezone for timestamps in logs and messages (IANA format, e.g. Europe/Moscow, America/New_York, UTC)
# RU: часовой пояс для времени в логах и сообщений (формат IANA, например, Europe/Moscow, America/New_York, UTC)
timezone: "%s"

# EN: how many recent chat messages will be checked for chat sync?
# RU: сколько последних сообщений в чате будет проверено на синхронизацию?
sync_history_depth: %d

# EN: will deleted messages from MAX be saved in Telegram with a special mark?
# RU: будут ли удаленные сообщения из MAX сохранены в Telegram с особым маркером?
save_deleted: %t

# EN: truncate long messages instead of skipping them (caption limit: 1024 chars, message limit: 4096 chars)
# RU: обрезать длинные сообщения вместо их пропуска (предел заголовка: 1024 символа, предел сообщения: 4096 символов)
truncate_long_messages: %t

# EN: Telegram Bot API server address (change it only if you use your own self-hosted Telegram Bot API server)
# RU: адрес сервера Telegram Bot API (меняйте только если используете свой self-hosted сервер Telegram Bot API)
telegram_api_url: "%s"

# EN: maximum size of media sent to Telegram in MB, larger files are not downloaded and a note with the file size is added to the message instead
# public Telegram Bot API: 50 MB for files and 10 MB for photos (larger photos are sent as files)
# self-hosted Telegram Bot API in --local mode: up to 2000 MB for files
# RU: максимальный размер медиа для отправки в Telegram в МБ, файлы больше не скачиваются, а к сообщению добавляется пометка с размером файла
# публичный Telegram Bot API: 50 МБ для файлов и 10 МБ для фото (фото больше отправляются как файлы)
# self-hosted Telegram Bot API в режиме --local: до 2000 МБ для файлов
telegram_file_size_limit_mb: %d
telegram_photo_size_limit_mb: %d

# EN: configuration of retries for sending Telegram messages
# RU: конфигурация повторных попыток отправлять Telegram сообщения
max_retries: %d
base_retry_delay: %s

# EN: configuration of retries for downloading media from MAX (photos, videos, files, audio)
# RU: конфигурация повторных попыток скачивания медиа из MAX (фото, видео, файлы, аудио)
media_download_max_retries: %d
media_download_retry_delay: %s

# EN: WebSocket ping timeout
# RU: таймаут для ping WebSocket
ping_timeout: %s

# EN: how often to retry authorization after the MAX session has expired, MAX_TOKEN is re-read from the .env file before every attempt
# RU: как часто повторять авторизацию после истечения сессии MAX, перед каждой попыткой MAX_TOKEN заново читается из файла .env
auth_retry_interval: %s

# EN: full simulation of the MAX web client: after connecting, the bot sends the same service requests as the browser (folders, stickers, stories, presence and so on)
# it makes the bot even harder to distinguish from a real browser, but increases traffic
# RU: полная симуляция веб-клиента MAX: после подключения бот отправляет те же служебные запросы, что и браузер (папки, стикеры, истории, статусы и т.д.)
# делает бота ещё менее отличимым от настоящего браузера, но увеличивает трафик
client_emulation: %t

# EN: ghost mode: the account is not shown as online in MAX, as if the browser tab is in the background
# RU: режим призрака: аккаунт не отображается в сети в MAX, как будто вкладка браузера свёрнута
ghost_mode: %t

# EN: mark forwarded messages as read in MAX, as if you have read them in the browser
# read_messages_delay: delay before marking a message as read (a random part of up to a half of it is added)
# RU: отмечать пересланные сообщения прочитанными в MAX, как будто вы прочитали их в браузере
# read_messages_delay: задержка перед отметкой о прочтении (к ней добавляется случайная часть до половины её значения)
read_messages: %t
read_messages_delay: %s

# EN: Telegram group with topics enabled, where a new topic is created automatically for every MAX chat without a route (0 = disabled)
# the bot must be an administrator of the group with the "Manage topics" right, created routes are saved to the chats section below
# RU: группа Telegram с включёнными темами, в которой для каждого чата MAX без маршрута автоматически создаётся новый топик (0 = отключено)
# бот должен быть администратором группы с правом «Управление темами», созданные маршруты сохраняются в раздел chats ниже
auto_topics_chat_id: %d

# EN: format of messages sent to Telegram (Go text/template syntax, HTML markup of Telegram is supported)
# the full list of variables and examples is in the documentation
# RU: формат сообщений, отправляемых в Telegram (синтаксис Go text/template, поддерживается HTML-разметка Telegram)
# полный список переменных и примеры есть в документации
message_format:
  # EN: format of date and time (Go layout: 02 - day, 01 - month, 2006 - year, 15 - hours, 04 - minutes, 05 - seconds)
  # RU: формат даты и времени (шаблон Go: 02 - день, 01 - месяц, 2006 - год, 15 - часы, 04 - минуты, 05 - секунды)
  time_format: "%s"

  # EN: separators of lists of users in events
  # RU: разделители списков пользователей в событиях
  list_separator: %s
  list_last_separator: %s

  # EN: regular message
  # RU: обычное сообщение
  message: |-
%s

  # EN: system event (joining, adding and removing participants, creating a chat)
  # RU: системное событие (вступление, добавление и удаление участников, создание чата)
  event: |-
%s

  # EN: texts of system events
  # RU: тексты системных событий
  events:
    join: %s
    add: %s
    remove: %s
    leave: %s
    create: %s

  # EN: note about a file that exceeds the Telegram size limit
  # RU: пометка о файле, превышающем ограничение Telegram по размеру
  file_too_large: %s

  # EN: title of automatically created topics
  # RU: название автоматически создаваемых топиков
  topic_title: %s

  # EN: debug messages sent to TG_DEBUG_USER_ID
  # RU: debug-сообщения, отправляемые TG_DEBUG_USER_ID
  debug:
    disconnected: %s
    reconnected: %s
    session_expired: %s
    session_restored: %s

# EN: chat routing configuration
# RU: конфигурация маршрутизации чатов
chats:
  # EN: e.g. 1: route MAX chat 0 to Telegram group / channel without topic
  # RU: например, 1: маршрутизировать чат MAX с id 0 в Telegram группу / канал без топика
  # - max_chat_id: 0
  #   telegram_chat_id: -1001234567890
  #   telegram_topic_id: 0

  # EN: e.g. 2: route MAX chat 123456789 to Telegram group -1001234567890 topic id 1
  # RU: например, 2: маршрутизировать чат MAX с id 123456789 в Telegram группу -1001234567890 в топик id 1
  # - max_chat_id: 123456789
  #   telegram_chat_id: -1001234567890
  #   telegram_topic_id: 1

  # EN: e.g. 3: route another MAX chat to different Telegram group / channel
  # RU: например, 3: маршрутизировать другой чат MAX в другую Telegram группу / канал
  # - max_chat_id: 987654321
  #   telegram_chat_id: -1009876543210
  #   telegram_topic_id: 0

# EN: proxy configuration (optional, can be used to access Telegram if it's blocked in your region)
# only SOCKS5 proxies are supported
# username and password fields are optional and only needed if your proxy requires authentication
# RU: конфигурация прокси (опционально, может быть использована для доступа к Telegram, если он заблокирован в вашем регионе)
# поддерживаются только прокси SOCKS5
# поля username и password являются необязательными и нужны только если ваш прокси требует аутентификацию
proxy:
  # EN: proxy for MAX
  # RU: прокси для MAX
  - max: false
    host: "proxy.example.com"
    port: 1080
    username: "proxyuser"
    password: "proxypass"
  # EN: proxy for Telegram
  # RU: прокси для Telegram
  - telegram: false
    host: "proxy.example.com"
    port: 1080
    username: "proxyuser"
    password: "proxypass"

# EN: browser that the bot introduces itself as, User-Agent, sec-ch-ua and Accept-Language are also added to all media requests
# auto_update: at startup the bot gets the current versions of MAX and Yandex Browser and uses them instead of the values below
# RU: браузер, которым представляется бот, User-Agent, sec-ch-ua и Accept-Language также добавляются ко всем запросам медиа
# auto_update: при запуске бот получает актуальные версии MAX и Яндекс Браузера и использует их вместо значений ниже
user_agent:
  auto_update: true
  user_agent: "%s"
  sec_ch_ua: %s
  sec_ch_ua_platform: %s
  accept_language: "%s"
  locale: "%s"
  device_locale: "%s"
  os_version: "%s"
  device_name: "%s"
  app_version: "%s"
  screen: "%s"
  timezone: "%s"

# EN: additional headers of media requests
# RU: дополнительные заголовки запросов медиа
video_headers: |
%s

audio_headers: |
%s

photo_headers: |
%s

file_headers: |
%s
`,
		AppName, AppVersion,
		DefaultEnvPath, DefaultDBPath, DefaultDownloadPath,
		DefaultLogPath, DefaultLogLevel, DefaultLogTimeFormat, DefaultLogFormat, DefaultLogFormat,
		DefaultLogMaxSizeMB, DefaultLogMaxFiles, DefaultLogMaxAge,
		DefaultSaveMedia,
		DefaultDownloadMaxAge, DefaultDownloadMaxSizeMB, DefaultDownloadCleanupInterval,
		DefaultTimezone,
		DefaultSyncHistoryDepth,
		DefaultSaveDeleted,
		DefaultTruncateLongMessages,
		DefaultTelegramAPIURL, DefaultTelegramFileLimitMB, DefaultTelegramPhotoLimitMB,
		DefaultMaxRetries, DefaultBaseRetryDelay,
		DefaultMediaDownloadMaxRetries, DefaultMediaDownloadRetryDelay,
		DefaultPingTimeout,
		DefaultAuthRetryInterval,
		DefaultClientEmulation,
		DefaultGhostMode,
		DefaultReadMessages,
		DefaultReadMessagesDelay,
		DefaultAutoTopicsChatID,
		DefaultTimeFormat,
		yamlQuote(DefaultListSeparator),
		yamlQuote(DefaultListLastSeparator),
		yamlBlock(DefaultMessageTemplate, "    "),
		yamlBlock(DefaultEventTemplate, "    "),
		yamlQuote(DefaultEventJoinTemplate),
		yamlQuote(DefaultEventAddTemplate),
		yamlQuote(DefaultEventRemoveTemplate),
		yamlQuote(DefaultEventLeaveTemplate),
		yamlQuote(DefaultEventCreateTemplate),
		yamlQuote(DefaultFileTooLargeTemplate),
		yamlQuote(DefaultTopicTitleTemplate),
		yamlQuote(DefaultDebugDisconnectedTemplate),
		yamlQuote(DefaultDebugReconnectedTemplate),
		yamlQuote(DefaultDebugSessionExpiredTemplate),
		yamlQuote(DefaultDebugSessionRestoredTemplate),
		DefaultUserAgent,
		yamlQuote(DefaultSecChUA),
		yamlQuote(DefaultSecChUAPlatform),
		DefaultAcceptLanguage,
		DefaultLocale,
		DefaultDeviceLocale,
		DefaultOSVersion,
		DefaultDeviceName,
		DefaultUAAppVersion,
		DefaultScreen,
		DefaultUATimezone,
		yamlBlock(DefaultVideoHeaders, "  "),
		yamlBlock(DefaultAudioHeaders, "  "),
		yamlBlock(DefaultPhotoHeaders, "  "),
		yamlBlock(DefaultFileHeaders, "  "),
	)

	return os.WriteFile(path, []byte(yamlContent), 0644)
}

func AppendChatRoute(path string, route ChatRoute, title string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	newline := "\n"
	if strings.Contains(string(data), "\r\n") {
		newline = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")

	title = strings.Join(strings.Fields(title), " ")
	buildEntry := func(indent string) []string {
		entry := []string{}
		if title != "" {
			entry = append(entry, indent+"# "+title)
		}
		return append(entry,
			fmt.Sprintf("%s- max_chat_id: %d", indent, route.MaxChatID),
			fmt.Sprintf("%s  telegram_chat_id: %d", indent, route.TelegramChatID),
			fmt.Sprintf("%s  telegram_topic_id: %d", indent, route.TelegramTopicID),
		)
	}

	chatsLine := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "chats:") {
			chatsLine = i
			break
		}
	}

	var result []string
	if chatsLine == -1 {
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		result = append(append(append(lines, "", "chats:"), buildEntry("  ")...), "")
	} else {
		rest := strings.TrimSpace(strings.TrimPrefix(lines[chatsLine], "chats:"))
		if rest != "" && !strings.HasPrefix(rest, "#") && rest != "[]" {
			return fmt.Errorf("unsupported format of the chats section in config file")
		}
		lines[chatsLine] = "chats:"

		end := len(lines)
		indent := ""
		for i := chatsLine + 1; i < len(lines); i++ {
			line := lines[i]
			if line != "" && line[0] != ' ' && line[0] != '	' && line[0] != '-' {
				end = i
				break
			}
			trimmed := strings.TrimLeft(line, " 	")
			if indent == "" && strings.HasPrefix(trimmed, "- ") {
				indent = line[:len(line)-len(trimmed)]
				if indent == "" {
					indent = "-"
				}
			}
		}
		if indent == "-" {
			indent = ""
		} else if indent == "" {
			indent = "  "
		}

		insertAt := chatsLine + 1
		hasRoutes := false
		for i := chatsLine + 1; i < end; i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed != "" {
				insertAt = i + 1
				if !strings.HasPrefix(trimmed, "#") {
					hasRoutes = true
				}
			}
		}

		entry := buildEntry(indent)
		if !hasRoutes && insertAt > chatsLine+1 {
			entry = append([]string{""}, entry...)
		}

		result = append(result, lines[:insertAt]...)
		result = append(result, entry...)
		result = append(result, lines[insertAt:]...)
	}

	content := strings.Join(result, "\n")

	var check Config
	if err := yaml.Unmarshal([]byte(content), &check); err != nil {
		return fmt.Errorf("failed to validate updated config: %w", err)
	}
	found := false
	for _, r := range check.ChatRoutes {
		if r == route {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("failed to validate updated config: route not found after update")
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(strings.ReplaceAll(content, "\n", newline)), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to replace config file: %w", err)
	}

	return nil
}
