package src

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

const (
	AppName            = "max2tg"
	DefaultAccountName = "main"
	AppVersion         = "2.4.0"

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

	DefaultTimezone                  = "Europe/Moscow"
	DefaultSyncHistoryDepth          = 30
	DefaultSaveDeleted               = true
	DefaultTruncateLongMessages      = true
	DefaultSplitLongMessages         = false
	DefaultAttachmentsWithoutCaption = AttachmentsWithSender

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
	DefaultTelegramToMax     = false
	DefaultTelegramTyping    = true
	DefaultShowOnline        = false

	DefaultUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 YaBrowser/26.12.1.2556 Safari/537.36"
	DefaultSecChUA         = `"Chromium";v="159", "Not/A)Brand";v="8", "YaBrowser";v="26.12", "Yowser";v="2.5"`
	DefaultSecChUAPlatform = `"Windows"`
	DefaultAcceptLanguage  = "ru,en;q=0.9"
	DefaultLocale          = "ru"
	DefaultDeviceLocale    = "ru"
	DefaultOSVersion       = "Windows"
	DefaultDeviceName      = "Yandex Browser 26.12.1.2556"
	DefaultUAAppVersion    = "26.12.10"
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

	DefaultEnvContent = `MAX_TOKEN=your_max_token_here
MAX_DEVICE_ID=your_device_id_here
TG_TOKEN=your_telegram_bot_token_here
TG_DEBUG_USER_ID=0
`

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
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 YaBrowser/26.11.2.1267 Safari/537.36",
	},
	"app_version": {"26.4.3", "26.4.7", "26.5.8", "26.9.9", "26.12.1"},
	"device_name": {"YandexBrowser", "Yandex Browser 26.11.2.1267"},
	"sec_ch_ua":   {`"Chromium";v="158", "Not.A/Brand";v="24", "YaBrowser";v="26.11", "Yowser";v="2.5"`},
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

var envReferencePattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func newDefaultConfig(path string) *Config {
	return &Config{
		Path:                      path,
		Log:                       LogConfig{Path: DefaultLogPath},
		EnvPath:                   DefaultEnvPath,
		DBPath:                    DefaultDBPath,
		DownloadPath:              DefaultDownloadPath,
		SaveMedia:                 DefaultSaveMedia,
		DownloadMaxAge:            DefaultDownloadMaxAge,
		DownloadMaxSizeMB:         DefaultDownloadMaxSizeMB,
		DownloadCleanupInterval:   DefaultDownloadCleanupInterval,
		Timezone:                  DefaultTimezone,
		SyncHistoryDepth:          DefaultSyncHistoryDepth,
		SaveDeleted:               DefaultSaveDeleted,
		TruncateLongMessages:      DefaultTruncateLongMessages,
		SplitLongMessages:         DefaultSplitLongMessages,
		AttachmentsWithoutCaption: DefaultAttachmentsWithoutCaption,
		MaxRetries:                DefaultMaxRetries,
		BaseRetryDelay:            DefaultBaseRetryDelay,
		MediaDownloadMaxRetries:   DefaultMediaDownloadMaxRetries,
		MediaDownloadRetryDelay:   DefaultMediaDownloadRetryDelay,
		PingTimeout:               DefaultPingTimeout,
		AuthRetryInterval:         DefaultAuthRetryInterval,
		ClientEmulation:           DefaultClientEmulation,
		GhostMode:                 DefaultGhostMode,
		ReadMessages:              DefaultReadMessages,
		ReadMessagesDelay:         DefaultReadMessagesDelay,
		TelegramToMax:             TelegramToMaxConfig{Enabled: DefaultTelegramToMax, Typing: DefaultTelegramTyping, ShowOnline: DefaultShowOnline},
		VideoHeaders:              DefaultVideoHeaders,
		AudioHeaders:              DefaultAudioHeaders,
		PhotoHeaders:              DefaultPhotoHeaders,
		FileHeaders:               DefaultFileHeaders,
		UserAgent:                 defaultUserAgentConfig(),
	}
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

func LoadConfig(configPath string) (*AppConfig, error) {
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if err := CreateDefaultConfig(configPath); err != nil {
			return nil, fmt.Errorf("failed to create default config: %w", err)
		}
		fmt.Printf("Created default config at %s\n", configPath)
	} else if err != nil {
		return nil, fmt.Errorf("error checking config file: %w", err)
	}

	app, err := parseConfig(configPath, true)
	if err != nil {
		return nil, err
	}

	if err := ensureDirs(app.Global); err != nil {
		return nil, fmt.Errorf("failed to create directories: %w", err)
	}

	return app, nil
}

func parseConfig(configPath string, createEnv bool) (*AppConfig, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("config file %s is empty or invalid", configPath)
	}
	root := document.Content[0]

	if err := checkLegacyConfig(root); err != nil {
		return nil, err
	}

	var paths struct {
		EnvPath string `yaml:"env_path"`
	}
	if err := root.Decode(&paths); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	env, err := loadEnv(valueOrDefault(paths.EnvPath, DefaultEnvPath), createEnv)
	if err != nil {
		return nil, err
	}
	if missing := expandEnv(root, env); len(missing) > 0 {
		return nil, fmt.Errorf("variables %s are used in config but not set in .env or environment", strings.Join(missing, ", "))
	}

	app := &AppConfig{Path: configPath, Global: newDefaultConfig(configPath)}
	if err := root.Decode(app.Global); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}
	if err := normalizeConfig(app.Global); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	var sections struct {
		Bots     []*BotConfig `yaml:"bots"`
		Accounts []yaml.Node  `yaml:"accounts"`
	}
	if err := root.Decode(&sections); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if app.Bots, err = prepareBots(sections.Bots); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	if len(sections.Accounts) == 0 {
		return nil, fmt.Errorf("config validation failed: no MAX accounts in the accounts section")
	}

	names := map[string]bool{}
	for i := range sections.Accounts {
		account := newDefaultConfig(configPath)
		if err := root.Decode(account); err != nil {
			return nil, fmt.Errorf("failed to parse config file: %w", err)
		}
		if err := sections.Accounts[i].Decode(account); err != nil {
			return nil, fmt.Errorf("failed to parse account #%d: %w", i+1, err)
		}
		if key := globalKeyInAccount(&sections.Accounts[i]); key != "" {
			return nil, fmt.Errorf("config validation failed: account #%d: %s is a general setting and cannot be set inside an account, move it to the top level of the config", i+1, key)
		}

		if account.Name == "" {
			if len(sections.Accounts) > 1 {
				return nil, fmt.Errorf("config validation failed: account #%d has no name", i+1)
			}
			account.Name = DefaultAccountName
		}
		if names[account.Name] {
			return nil, fmt.Errorf("config validation failed: account name %q is used more than once", account.Name)
		}
		names[account.Name] = true

		if err := prepareAccount(account, app.Bots); err != nil {
			return nil, fmt.Errorf("config validation failed: account %s: %w", account.Name, err)
		}
		app.Accounts = append(app.Accounts, account)
	}

	if err := checkTelegramRoutes(app.Accounts); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return app, nil
}

func checkTelegramRoutes(accounts []*Config) error {
	owners := map[string]string{}
	for _, account := range accounts {
		if !account.TelegramToMax.Enabled {
			continue
		}
		for _, route := range account.ChatRoutes {
			key := fmt.Sprintf("%s/%d/%d", account.Bot, route.TelegramChatID, route.TelegramTopicID)
			if owner, ok := owners[key]; ok {
				return fmt.Errorf("Telegram chat %d (topic %d) is used by several routes of %s and %s with telegram_to_max, messages from it cannot be routed to MAX", route.TelegramChatID, route.TelegramTopicID, owner, account.Name)
			}
			owners[key] = account.Name
		}
	}
	return nil
}

var globalKeys = map[string]bool{
	"env_path":                   true,
	"db_path":                    true,
	"download_path":              true,
	"log":                        true,
	"save_media":                 true,
	"download_max_age":           true,
	"download_max_size_mb":       true,
	"download_cleanup_interval":  true,
	"media_download_max_retries": true,
	"media_download_retry_delay": true,
	"max_retries":                true,
	"base_retry_delay":           true,
}

func globalKeyInAccount(account *yaml.Node) string {
	for i := 0; i+1 < len(account.Content); i += 2 {
		if key := account.Content[i].Value; globalKeys[key] {
			return key
		}
	}
	return ""
}

func checkLegacyConfig(root *yaml.Node) error {
	legacyErr := fmt.Errorf("config has the format of %s 1.x, convert it with tools/migrate_1.5.0_to_2.0.0.py", AppName)
	hasAccounts := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i].Value, root.Content[i+1]
		if key == "chats" || (key == "proxy" && value.Kind == yaml.SequenceNode) {
			return legacyErr
		}
		if key == "accounts" {
			hasAccounts = true
		}
	}
	if !hasAccounts {
		return legacyErr
	}
	return nil
}

func loadEnv(envPath string, create bool) (map[string]string, error) {
	if _, err := os.Stat(envPath); err != nil {
		if !os.IsNotExist(err) || !create {
			return nil, fmt.Errorf("error checking .env file: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(envPath), 0755); err != nil {
			return nil, fmt.Errorf("failed to create directory for .env file: %w", err)
		}
		if err := os.WriteFile(envPath, []byte(DefaultEnvContent), 0600); err != nil {
			return nil, fmt.Errorf("failed to create .env file: %w", err)
		}
		return nil, fmt.Errorf("created .env file at %s, please fill in your credentials", envPath)
	}

	values, err := godotenv.Read(envPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", envPath, err)
	}
	return values, nil
}

func expandEnv(node *yaml.Node, env map[string]string) []string {
	var missing []string
	seen := map[string]bool{}

	var walk func(node *yaml.Node)
	walk = func(node *yaml.Node) {
		if node.Kind == yaml.ScalarNode && strings.Contains(node.Value, "${") {
			node.Value = envReferencePattern.ReplaceAllStringFunc(node.Value, func(reference string) string {
				name := envReferencePattern.FindStringSubmatch(reference)[1]
				if value, ok := os.LookupEnv(name); ok {
					return value
				}
				if value, ok := env[name]; ok {
					return value
				}
				if !seen[name] {
					seen[name] = true
					missing = append(missing, name)
				}
				return ""
			})
			if node.Style == 0 {
				node.Tag = ""
			}
		}
		for _, child := range node.Content {
			walk(child)
		}
	}
	walk(node)
	return missing
}

func prepareBots(bots []*BotConfig) ([]*BotConfig, error) {
	if len(bots) == 0 {
		return nil, fmt.Errorf("no Telegram bots in the bots section")
	}
	names := map[string]bool{}
	for i, bot := range bots {
		if bot.Name == "" {
			if len(bots) > 1 {
				return nil, fmt.Errorf("bot #%d has no name", i+1)
			}
			bot.Name = DefaultAccountName
		}
		if names[bot.Name] {
			return nil, fmt.Errorf("bot name %q is used more than once", bot.Name)
		}
		names[bot.Name] = true

		if isPlaceholder(bot.Token) {
			return nil, fmt.Errorf("bot %s: token is not set", bot.Name)
		}
		bot.APIURL = strings.TrimRight(strings.TrimSpace(bot.APIURL), "/")
		if bot.APIURL == "" {
			bot.APIURL = DefaultTelegramAPIURL
		}
		if bot.FileSizeLimitMB <= 0 {
			bot.FileSizeLimitMB = DefaultTelegramFileLimitMB
		}
		if bot.PhotoSizeLimitMB <= 0 {
			bot.PhotoSizeLimitMB = DefaultTelegramPhotoLimitMB
		}
		proxy, err := ParseProxy(bot.Proxy)
		if err != nil {
			return nil, fmt.Errorf("bot %s: %w", bot.Name, err)
		}
		bot.ProxyConfig = proxy
	}
	return bots, nil
}

func isPlaceholder(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.HasPrefix(value, "your_")
}

func normalizeConfig(cfg *Config) error {
	if cfg.MediaDownloadMaxRetries <= 0 {
		cfg.MediaDownloadMaxRetries = DefaultMediaDownloadMaxRetries
	}
	if cfg.MediaDownloadRetryDelay <= 0 {
		cfg.MediaDownloadRetryDelay = DefaultMediaDownloadRetryDelay
	}
	if cfg.DownloadCleanupInterval <= 0 {
		cfg.DownloadCleanupInterval = DefaultDownloadCleanupInterval
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = DefaultMaxRetries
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
	if cfg.EnvPath == "" {
		cfg.EnvPath = DefaultEnvPath
	}

	switch cfg.AttachmentsWithoutCaption {
	case "":
		cfg.AttachmentsWithoutCaption = DefaultAttachmentsWithoutCaption
	case AttachmentsWithSender, AttachmentsOnlyAttachment, AttachmentsOnlyNote:
	default:
		return fmt.Errorf("invalid attachments_without_caption: %q, expected %s, %s or %s",
			cfg.AttachmentsWithoutCaption, AttachmentsWithSender, AttachmentsOnlyAttachment, AttachmentsOnlyNote)
	}

	applyUserAgentDefaults(cfg)

	formatter, err := NewFormatter(cfg.MessageFormat, cfg.GetTimezone())
	if err != nil {
		return err
	}
	formatter.noteOnly = cfg.AttachmentsWithoutCaption == AttachmentsOnlyNote
	cfg.Formatter = formatter
	return nil
}

func prepareAccount(account *Config, bots []*BotConfig) error {
	if isPlaceholder(account.Token) {
		return fmt.Errorf("MAX token is not set")
	}
	if isPlaceholder(account.DeviceID) {
		return fmt.Errorf("MAX device id is not set")
	}

	var bot *BotConfig
	for _, candidate := range bots {
		if candidate.Name == account.Bot || (account.Bot == "" && len(bots) == 1) {
			bot = candidate
			break
		}
	}
	if bot == nil {
		if account.Bot == "" {
			return fmt.Errorf("bot is not set, there are several bots in the bots section")
		}
		return fmt.Errorf("bot %q not found in the bots section", account.Bot)
	}
	account.Bot = bot.Name
	account.TGToken = bot.Token
	account.TelegramAPIURL = bot.APIURL
	account.TelegramFileLimitMB = bot.FileSizeLimitMB
	account.TelegramPhotoLimitMB = bot.PhotoSizeLimitMB
	account.TelegramProxy = bot.ProxyConfig

	proxy, err := ParseProxy(account.Proxy)
	if err != nil {
		return err
	}
	account.MaxProxy = proxy

	if len(account.ChatRoutes) == 0 && account.AutoTopicsChatID == 0 {
		return fmt.Errorf("no chat routes: at least one route must be defined in chats or auto_topics_chat_id must be set")
	}
	for i, route := range account.ChatRoutes {
		if route.TelegramChatID == 0 {
			return fmt.Errorf("invalid route at index %d: telegram_chat_id cannot be zero", i)
		}
	}
	if account.TelegramToMax.Enabled && len(account.TelegramToMax.AllowedUsers) == 0 {
		return fmt.Errorf("telegram_to_max is enabled, but telegram_to_max.allowed_users is empty")
	}

	return normalizeConfig(account)
}

func (c *Config) ReloadCredentials() error {
	app, err := parseConfig(c.Path, false)
	if err != nil {
		return err
	}
	for _, account := range app.Accounts {
		if account.Name != c.Name {
			continue
		}
		if account.Token != c.Token {
			c.Token = account.Token
			c.Logger("max").Infof("MAX token was updated")
		}
		if account.DeviceID != c.DeviceID {
			c.DeviceID = account.DeviceID
			c.Logger("max").Infof("MAX device id was updated")
		}
		return nil
	}
	return fmt.Errorf("account %s not found in %s", c.Name, c.Path)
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
		if !reportedUpgrades[key] {
			reportedUpgrades[key] = true
			fmt.Printf("Outdated default value of %s in config was replaced with the current default\n", key)
		}
		*value = fallback
	}
}

var reportedUpgrades = map[string]bool{}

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

# EN: the config consists of the following parts:
#   1. general settings of the program: paths, timezone and logs
#   2. bots and accounts: Telegram bots and MAX accounts with their routes
#   3. shared settings of accounts: features, message format, connection and browser, every account can override any of them
#   4. media: saving, cleanup and retries, general settings of the program
# settings of the first and the fourth parts cannot be set inside an account
# values like ${NAME} are taken from the .env file (env_path) or environment variables, so tokens do not have to be stored in this file
# RU: конфиг состоит из следующих частей:
#   1. общие настройки программы: пути, часовой пояс и логи
#   2. боты и аккаунты: Telegram-боты и аккаунты MAX с их маршрутами
#   3. общие настройки аккаунтов: функции, формат сообщений, подключение и браузер, каждый аккаунт может переопределить любую из них
#   4. медиа: сохранение, очистка и повторные попытки, общие настройки программы
# настройки первой и четвёртой частей нельзя указать внутри аккаунта
# значения вида ${NAME} берутся из файла .env (env_path) или переменных окружения, поэтому токены не обязательно хранить в этом файле

# EN: ===== 1. general settings of the program, they cannot be set inside an account =====
# RU: ===== 1. общие настройки программы, их нельзя указать внутри аккаунта =====

# EN: paths to data
# RU: пути к данным
env_path: "%s"
db_path: "%s"
download_path: "%s"

# EN: timezone for timestamps in logs and messages (IANA format, e.g. Europe/Moscow, America/New_York, UTC), an account can set its own timezone for its messages
# RU: часовой пояс для времени в логах и сообщений (формат IANA, например, Europe/Moscow, America/New_York, UTC), аккаунт может указать свой часовой пояс для своих сообщений
timezone: "%s"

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

# EN: ===== 2. bots and accounts =====
# RU: ===== 2. боты и аккаунты =====

# EN: Telegram bots, every account sends messages through one of them, one bot can be used by several accounts
# token: token of the bot from @BotFather
# api_url: Telegram Bot API server address (change it only if you use your own self-hosted Telegram Bot API server)
# file_size_limit_mb and photo_size_limit_mb: maximum size of media sent to Telegram in MB, larger files are not downloaded and a note with the file size is added to the message instead
#   public Telegram Bot API: 50 MB for files and 10 MB for photos (larger photos are sent as files), self-hosted Telegram Bot API in --local mode: up to 2000 MB for files
# proxy: SOCKS5 proxy for Telegram in the format socks5://user:password@host:port (empty = direct connection)
# RU: Telegram-боты, каждый аккаунт отправляет сообщения через одного из них, один бот может использоваться несколькими аккаунтами
# token: токен бота от @BotFather
# api_url: адрес сервера Telegram Bot API (меняйте только если используете свой self-hosted сервер Telegram Bot API)
# file_size_limit_mb и photo_size_limit_mb: максимальный размер медиа для отправки в Telegram в МБ, файлы больше не скачиваются, а к сообщению добавляется пометка с размером файла
#   публичный Telegram Bot API: 50 МБ для файлов и 10 МБ для фото (фото больше отправляются как файлы), self-hosted Telegram Bot API в режиме --local: до 2000 МБ для файлов
# proxy: SOCKS5-прокси для Telegram в формате socks5://user:password@host:port (пусто = прямое подключение)
bots:
  - name: "%s"
    token: "${TG_TOKEN}"
    api_url: "%s"
    file_size_limit_mb: %d
    photo_size_limit_mb: %d
    proxy: ""

# EN: MAX accounts
# name: name of the account in logs and in the database, do not change it after the first start
# token and device_id: credentials of the MAX session (see the documentation)
# bot: name of the bot from the bots section (can be omitted if there is only one bot)
# debug_user_id: Telegram user who receives notifications about disconnections and expired sessions (0 = disabled)
# auto_topics_chat_id: Telegram group with topics enabled, where a new topic is created automatically for every MAX chat without a route (0 = disabled)
#   the bot must be an administrator of the group with the "Manage topics" right, created routes are saved to the database
# chats: routes of MAX chats to Telegram chats and topics
# any shared setting from the third part of the file (proxy, ghost_mode, user_agent, message_format and others) can be overridden inside an account
# RU: аккаунты MAX
# name: имя аккаунта в логах и в базе данных, не меняйте его после первого запуска
# token и device_id: данные сессии MAX (см. документацию)
# bot: имя бота из раздела bots (можно не указывать, если бот один)
# debug_user_id: пользователь Telegram, которому приходят уведомления об отключениях и истечении сессии (0 = отключено)
# auto_topics_chat_id: группа Telegram с включёнными темами, в которой для каждого чата MAX без маршрута автоматически создаётся новый топик (0 = отключено)
#   бот должен быть администратором группы с правом "Управление темами", созданные маршруты сохраняются в базу данных
# chats: маршруты чатов MAX в чаты и топики Telegram
# любую общую настройку из третьей части файла (proxy, ghost_mode, user_agent, message_format и другие) можно переопределить внутри аккаунта
accounts:
  - name: "%s"
    token: "${MAX_TOKEN}"
    device_id: "${MAX_DEVICE_ID}"
    bot: "%s"
    debug_user_id: ${TG_DEBUG_USER_ID}
    auto_topics_chat_id: %d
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

  # EN: e.g. a second account with its own proxy and the ghost mode, its credentials are stored in .env as SECOND_MAX_TOKEN and SECOND_MAX_DEVICE_ID
  # RU: например, второй аккаунт со своим прокси и режимом призрака, его данные хранятся в .env как SECOND_MAX_TOKEN и SECOND_MAX_DEVICE_ID
  # - name: "second"
  #   token: "${SECOND_MAX_TOKEN}"
  #   device_id: "${SECOND_MAX_DEVICE_ID}"
  #   bot: "main"
  #   proxy: "socks5://user:password@proxy.example.com:1080"
  #   ghost_mode: true
  #   chats:
  #     - max_chat_id: 987654321
  #       telegram_chat_id: -1009876543210
  #       telegram_topic_id: 0

# EN: ===== 3. shared settings of accounts, every account can override them in the accounts section =====
# RU: ===== 3. общие настройки аккаунтов, каждый аккаунт может переопределить их в разделе accounts =====

# EN: sending messages from Telegram to MAX: messages written in a routed Telegram chat or topic are sent to the linked MAX chat from the account
# a reply to a message in Telegram becomes a reply to the same message in MAX, before sending the MAX chat is marked as read
# edited messages are edited in MAX too
# the bot must see messages of the group: disable the privacy mode in @BotFather or make the bot an administrator
# allowed_users: Telegram user IDs that are allowed to write to MAX, messages of other users are ignored
# typing: show "typing..." in MAX before sending, as a real user does
# show_online: in the ghost mode, show the account online for a minute after sending, as a real user who has just written a message
# RU: отправка сообщений из Telegram в MAX: сообщения, написанные в чате или топике Telegram с маршрутом, отправляются в связанный чат MAX от имени аккаунта
# ответ на сообщение в Telegram становится ответом на то же сообщение в MAX, перед отправкой чат MAX отмечается прочитанным
# отредактированные сообщения редактируются и в MAX
# бот должен видеть сообщения группы: отключите privacy mode в @BotFather или сделайте бота администратором
# allowed_users: ID пользователей Telegram, которым разрешено писать в MAX, сообщения остальных пользователей игнорируются
# typing: показывать "печатает..." в MAX перед отправкой, как это делает настоящий пользователь
# show_online: в режиме призрака показывать аккаунт в сети в течение минуты после отправки, как настоящего пользователя, который только что написал сообщение
telegram_to_max:
  enabled: %t
  allowed_users: []
  typing: %t
  show_online: %t

# EN: ghost mode: the account is not shown as online in MAX, as if the browser tab is in the background
# RU: режим призрака: аккаунт не отображается в сети в MAX, как будто вкладка браузера свёрнута
ghost_mode: %t

# EN: mark forwarded messages as read in MAX, as if you have read them in the browser
# read_messages_delay: delay before marking a message as read (a random part of up to a half of it is added)
# RU: отмечать пересланные сообщения прочитанными в MAX, как будто вы прочитали их в браузере
# read_messages_delay: задержка перед отметкой о прочтении (к ней добавляется случайная часть до половины её значения)
read_messages: %t
read_messages_delay: %s

# EN: how many recent chat messages will be checked for chat sync?
# RU: сколько последних сообщений в чате будет проверено на синхронизацию?
sync_history_depth: %d

# EN: will deleted messages from MAX be saved in Telegram with a special mark?
# RU: будут ли удаленные сообщения из MAX сохранены в Telegram с особым маркером?
save_deleted: %t

# EN: truncate long messages instead of skipping them (caption limit: 1024 chars, message limit: 4096 chars)
# RU: обрезать длинные сообщения вместо их пропуска (предел заголовка: 1024 символа, предел сообщения: 4096 символов)
truncate_long_messages: %t

# EN: send long messages in full as several messages in a row, truncate_long_messages is not used then
# RU: отправлять длинные сообщения целиком, несколькими сообщениями подряд, truncate_long_messages при этом не используется
split_long_messages: %t

# EN: how to send attachments that cannot have a caption in Telegram: stickers, voice and video messages, polls, locations, contacts
# with_sender = a message with the sender and time, then the attachment
# only_attachment = only the attachment, without the sender and time
# only_note = only a message with the sender, time and a note such as [Стикер]
# RU: как отправлять вложения, у которых в Telegram не может быть подписи: стикеры, голосовые и видеосообщения, опросы, геопозиция, контакты
# with_sender = сообщение с отправителем и временем, а следом вложение
# only_attachment = только вложение, без отправителя и времени
# only_note = только сообщение с отправителем, временем и пометкой, например [Стикер]
attachments_without_caption: %s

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

  # EN: system event (joining, adding and removing participants, creating a chat, a new title or photo, pinning)
  # RU: системное событие (вступление, добавление и удаление участников, создание чата, новое название или фото, закрепление)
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
    rename: %s
    photo: %s
    pin: %s

  # EN: texts for attachments that are not sent as media, link is used for link previews and for buttons of bots under albums
  # poll_text is used only when Telegram did not accept the poll
  # sticker, voice and video_note are used with attachments_without_caption: only_note, sticker also when the sticker could not be sent
  # RU: тексты для вложений, которые не отправляются как медиа, link используется для превью ссылок и для кнопок ботов под альбомами
  # poll_text используется, только если Telegram не принял опрос
  # sticker, voice и video_note используются при attachments_without_caption: only_note, sticker ещё и если стикер не удалось отправить
  attachments:
    sticker: %s
    voice: %s
    video_note: %s
    contact: %s
    location: %s
    poll: %s
    poll_text: |-
%s
    music: %s
    call: %s
    link: %s
    story_reply: %s
    unsupported: %s

  # EN: reply to a message deleted in MAX when its text is no longer known (with save_deleted: true)
  # RU: ответ на сообщение, удалённое в MAX, если его текст уже неизвестен (при save_deleted: true)
  deleted: %s

  # EN: note about a file that exceeds the Telegram size limit
  # RU: пометка о файле, превышающем ограничение Telegram по размеру
  file_too_large: %s

  # EN: reply in Telegram when a message could not be sent to MAX
  # RU: ответ в Telegram, если сообщение не удалось отправить в MAX
  send_failed: %s

  # EN: title of automatically created topics
  # RU: название автоматически создаваемых топиков
  topic_title: %s

  # EN: debug messages sent to debug_user_id
  # RU: debug-сообщения, отправляемые debug_user_id
  debug:
    disconnected: %s
    reconnected: %s
    session_expired: %s
    session_restored: %s

# EN: SOCKS5 proxy for MAX in the format socks5://user:password@host:port (empty = direct connection)
# RU: SOCKS5-прокси для MAX в формате socks5://user:password@host:port (пусто = прямое подключение)
proxy: ""

# EN: how often to retry authorization after the MAX session has expired, the token is re-read from the .env file before every attempt
# RU: как часто повторять авторизацию после истечения сессии MAX, перед каждой попыткой токен заново читается из файла .env
auth_retry_interval: %s

# EN: WebSocket ping timeout
# RU: таймаут для ping WebSocket
ping_timeout: %s

# EN: full simulation of the MAX web client: after connecting, the bot sends the same service requests as the browser (folders, stickers, stories, presence and so on)
# it makes the bot even harder to distinguish from a real browser, but increases traffic
# RU: полная симуляция веб-клиента MAX: после подключения бот отправляет те же служебные запросы, что и браузер (папки, стикеры, истории, статусы и т.д.)
# делает бота ещё менее отличимым от настоящего браузера, но увеличивает трафик
client_emulation: %t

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

# EN: ===== 4. media, general settings of the program, they cannot be set inside an account =====
# RU: ===== 4. медиа, общие настройки программы, их нельзя указать внутри аккаунта =====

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

# EN: configuration of retries for downloading media from MAX (photos, videos, files, audio)
# RU: конфигурация повторных попыток скачивания медиа из MAX (фото, видео, файлы, аудио)
media_download_max_retries: %d
media_download_retry_delay: %s

# EN: configuration of retries for sending Telegram messages, rate limits and unavailability of Telegram are waited out without losing messages, max_retries limits only retries of media that could not be read from MAX
# RU: конфигурация повторных попыток отправлять Telegram сообщения, ограничения частоты и недоступность Telegram пережидаются без потери сообщений, max_retries ограничивает только повторы медиа, которые не удалось прочитать из MAX
max_retries: %d
base_retry_delay: %s
`,
		AppName, AppVersion,
		DefaultEnvPath, DefaultDBPath, DefaultDownloadPath,
		DefaultTimezone,
		DefaultLogPath, DefaultLogLevel, DefaultLogTimeFormat, DefaultLogFormat, DefaultLogFormat,
		DefaultLogMaxSizeMB, DefaultLogMaxFiles, DefaultLogMaxAge,
		DefaultAccountName, DefaultTelegramAPIURL, DefaultTelegramFileLimitMB, DefaultTelegramPhotoLimitMB,
		DefaultAccountName, DefaultAccountName, DefaultAutoTopicsChatID,
		DefaultTelegramToMax, DefaultTelegramTyping, DefaultShowOnline,
		DefaultGhostMode,
		DefaultReadMessages, DefaultReadMessagesDelay,
		DefaultSyncHistoryDepth,
		DefaultSaveDeleted,
		DefaultTruncateLongMessages,
		DefaultSplitLongMessages,
		DefaultAttachmentsWithoutCaption,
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
		yamlQuote(DefaultEventRenameTemplate),
		yamlQuote(DefaultEventPhotoTemplate),
		yamlQuote(DefaultEventPinTemplate),
		yamlQuote(DefaultAttachmentStickerTemplate),
		yamlQuote(DefaultAttachmentVoiceTemplate),
		yamlQuote(DefaultAttachmentVideoNoteTemplate),
		yamlQuote(DefaultAttachmentContactTemplate),
		yamlQuote(DefaultAttachmentLocationTemplate),
		yamlQuote(DefaultAttachmentPollTemplate),
		yamlBlock(DefaultAttachmentPollTextTemplate, "      "),
		yamlQuote(DefaultAttachmentMusicTemplate),
		yamlQuote(DefaultAttachmentCallTemplate),
		yamlQuote(DefaultAttachmentLinkTemplate),
		yamlQuote(DefaultAttachmentStoryReplyTemplate),
		yamlQuote(DefaultAttachmentUnsupportedTemplate),
		yamlQuote(DefaultDeletedTemplate),
		yamlQuote(DefaultFileTooLargeTemplate),
		yamlQuote(DefaultSendFailedTemplate),
		yamlQuote(DefaultTopicTitleTemplate),
		yamlQuote(DefaultDebugDisconnectedTemplate),
		yamlQuote(DefaultDebugReconnectedTemplate),
		yamlQuote(DefaultDebugSessionExpiredTemplate),
		yamlQuote(DefaultDebugSessionRestoredTemplate),
		DefaultAuthRetryInterval,
		DefaultPingTimeout,
		DefaultClientEmulation,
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
		DefaultSaveMedia,
		DefaultDownloadMaxAge, DefaultDownloadMaxSizeMB, DefaultDownloadCleanupInterval,
		DefaultMediaDownloadMaxRetries, DefaultMediaDownloadRetryDelay,
		DefaultMaxRetries, DefaultBaseRetryDelay,
	)

	return os.WriteFile(path, []byte(yamlContent), 0644)
}
