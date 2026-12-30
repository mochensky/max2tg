package src

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// IsAudioFile returns true for file extensions that Telegram can play inline as audio.
func IsAudioFile(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".mp3", ".m4a", ".aac", ".flac", ".ogg", ".oga", ".opus", ".wav":
		return true
	}
	return false
}

func parseInt(v interface{}) (int, bool) {
	value, ok := parseInt64(v)
	return int(value), ok
}

func GetMessageTime(message Message) int64 {
	if message.Time != nil {
		return *message.Time
	}
	return 0
}

func SanitizeFilename(name string) string {
	safe := ""
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' || r == ' ' {
			safe += string(r)
		}
	}
	for len(safe) > 0 && safe[len(safe)-1] == '.' {
		safe = safe[:len(safe)-1]
	}
	return strings.TrimSpace(safe)
}

const (
	animatedStickerExt     = ".tgs"
	animatedStickerSide    = 512
	animatedStickerMaxSize = 64 * 1024
	animationMaxSize       = 8 << 20
)

type MediaFile struct {
	Name     string
	Size     int64
	TooLarge bool
	path     string
	stream   func() (io.ReadCloser, error)
}

func (m *MediaFile) Open() (io.ReadCloser, error) {
	if m.path != "" {
		return os.Open(m.path)
	}
	return m.stream()
}

func mediaTimeout(sizeLimit int64) time.Duration {
	return 10*time.Minute + time.Duration(sizeLimit/(256*1024))*time.Second
}

func FormatFileSize(size int64) string {
	if size >= 1024*1024*1024 {
		return fmt.Sprintf("%.1fГБ", float64(size)/1024/1024/1024)
	}
	return fmt.Sprintf("%.1fМБ", float64(size)/1024/1024)
}

type mediaSource struct {
	kind      string
	id        int
	url       string
	headers   string
	filePath  string
	knownSize int64
	sizeLimit int64
	userAgent *UserAgentConfig
	proxyCfg  *ProxyConfig
	log       *Logger
}

func (s mediaSource) client() *http.Client {
	client, err := BuildHTTPClientWithProxy(s.proxyCfg, mediaTimeout(s.sizeLimit))
	if err != nil {
		s.log.Warnf("Failed to configure proxy for %s download %d: %v", s.kind, s.id, err)
		client = &http.Client{Timeout: mediaTimeout(s.sizeLimit)}
	}
	return client
}

func (s mediaSource) request(client *http.Client) (*http.Response, error) {
	req, err := http.NewRequest("GET", s.url, nil)
	if err != nil {
		return nil, err
	}

	if s.userAgent != nil {
		req.Header.Set("User-Agent", s.userAgent.UserAgent)
		if s.userAgent.AcceptLanguage != "" {
			req.Header.Set("Accept-Language", s.userAgent.AcceptLanguage)
		}
		if s.userAgent.SecChUA != "" {
			req.Header.Set("sec-ch-ua", s.userAgent.SecChUA)
			req.Header.Set("sec-ch-ua-mobile", "?0")
		}
		if s.userAgent.SecChUAPlatform != "" {
			req.Header.Set("sec-ch-ua-platform", s.userAgent.SecChUAPlatform)
		}
	}
	req.Header.Set("Accept-Encoding", "identity")
	for _, line := range strings.Split(s.headers, "\n") {
		if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
			req.Header.Set(strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	return resp, nil
}

func (s mediaSource) open() (io.ReadCloser, error) {
	resp, err := s.request(s.client())
	if err != nil {
		return nil, fmt.Errorf("failed to open %s %d: %w", s.kind, s.id, err)
	}
	return resp.Body, nil
}

func responseSize(resp *http.Response) int64 {
	if contentRange := resp.Header.Get("Content-Range"); contentRange != "" {
		if i := strings.LastIndex(contentRange, "/"); i != -1 {
			if total, err := strconv.ParseInt(contentRange[i+1:], 10, 64); err == nil {
				return total
			}
		}
	}
	return resp.ContentLength
}

func fetchMedia(source mediaSource, maxRetries int, retryDelay time.Duration, saveMedia bool) *MediaFile {
	name := filepath.Base(source.filePath)
	client := source.client()

	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			delay := retryDelay * time.Duration(1<<uint(attempt-1))
			source.log.Warnf("Retrying %s download %d (attempt %d/%d) after %v: %v", source.kind, source.id, attempt+1, maxRetries, delay, lastErr)
			time.Sleep(delay)
		}

		resp, err := source.request(client)
		if err != nil {
			lastErr = err
			continue
		}

		size := responseSize(resp)
		if size < 0 && source.knownSize > 0 {
			size = source.knownSize
		}

		if size > source.sizeLimit {
			resp.Body.Close()
			source.log.Warnf("The %s %d is too large for Telegram (%d bytes), skipping", source.kind, source.id, size)
			return &MediaFile{Name: name, Size: size, TooLarge: true}
		}

		if !saveMedia {
			resp.Body.Close()
			source.log.Debugf("The %s %d will be sent to Telegram without saving to disk (%d bytes)", source.kind, source.id, size)
			return &MediaFile{Name: name, Size: size, stream: source.open}
		}

		file, err := os.Create(source.filePath)
		if err != nil {
			resp.Body.Close()
			lastErr = err
			continue
		}

		written, err := io.Copy(file, io.LimitReader(resp.Body, source.sizeLimit+1))
		file.Close()
		if err != nil {
			resp.Body.Close()
			lastErr = err
			os.Remove(source.filePath)
			continue
		}

		if written > source.sizeLimit {
			os.Remove(source.filePath)
			rest, _ := io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			size = written + rest
			source.log.Warnf("The %s %d is too large for Telegram (%d bytes), skipping", source.kind, source.id, size)
			return &MediaFile{Name: name, Size: size, TooLarge: true}
		}
		resp.Body.Close()

		source.log.Debugf("The %s %d downloaded: %s", source.kind, source.id, source.filePath)
		return &MediaFile{Name: name, Size: written, path: source.filePath}
	}

	source.log.Errorf("Failed to download %s %d after %d attempts: %v", source.kind, source.id, maxRetries, lastErr)
	return nil
}

func newMediaSource(cfg *Config, kind string, id int, url, headers, filePath string) mediaSource {
	return mediaSource{
		kind:      kind,
		id:        id,
		url:       url,
		headers:   headers,
		filePath:  filePath,
		sizeLimit: cfg.GetTelegramFileSizeLimit(),
		userAgent: cfg.UserAgent,
		proxyCfg:  GetMaxProxy(cfg),
		log:       cfg.Logger("media"),
	}
}

func fetchConfiguredMedia(cfg *Config, source mediaSource) *MediaFile {
	return fetchMedia(source, cfg.MediaDownloadMaxRetries, cfg.MediaDownloadRetryDelay, cfg.SaveMedia)
}

func DownloadPhoto(cfg *Config, baseURL, photoToken string, photoID int) *MediaFile {
	return fetchConfiguredMedia(cfg, newMediaSource(cfg, "photo", photoID,
		fmt.Sprintf("%s&sig=%s", baseURL, photoToken),
		cfg.PhotoHeaders,
		filepath.Join(cfg.DownloadPath, "images", fmt.Sprintf("%d.webp", photoID))))
}

func DownloadGIF(cfg *Config, urlStr string, photoID int) *MediaFile {
	return fetchConfiguredMedia(cfg, newMediaSource(cfg, "GIF", photoID, urlStr,
		cfg.VideoHeaders,
		filepath.Join(cfg.DownloadPath, "videos", fmt.Sprintf("gif-%d.mp4", photoID))))
}

func isAnimatedSticker(file *MediaFile) bool {
	return strings.HasSuffix(file.Name, animatedStickerExt)
}

func animatedSticker(animation []byte) ([]byte, error) {
	var info struct {
		TGS    int     `json:"tgs"`
		Width  float64 `json:"w"`
		Height float64 `json:"h"`
	}
	if err := json.Unmarshal(animation, &info); err != nil {
		return nil, err
	}
	if info.Width != animatedStickerSide || info.Height != animatedStickerSide {
		return nil, fmt.Errorf("unsupported size %vx%v", info.Width, info.Height)
	}
	if info.TGS == 0 {
		animation = append([]byte(`{"tgs":1,`), bytes.TrimSpace(animation)[1:]...)
	}

	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(animation); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if packed.Len() > animatedStickerMaxSize {
		return nil, fmt.Errorf("animation is too large: %d bytes", packed.Len())
	}
	return packed.Bytes(), nil
}

func DownloadAnimatedSticker(cfg *Config, urlStr string, stickerID int) *MediaFile {
	source := newMediaSource(cfg, "animated sticker", stickerID, urlStr, cfg.PhotoHeaders, "")
	reader, err := source.open()
	if err != nil {
		source.log.Warnf("%v", err)
		return nil
	}
	defer reader.Close()

	animation, err := io.ReadAll(io.LimitReader(reader, animationMaxSize))
	if err == nil {
		animation, err = animatedSticker(animation)
	}
	if err != nil {
		source.log.Warnf("Animation of the sticker %d cannot be sent, using its picture: %v", stickerID, err)
		return nil
	}
	return &MediaFile{
		Name:   fmt.Sprintf("sticker-%d%s", stickerID, animatedStickerExt),
		Size:   int64(len(animation)),
		stream: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(animation)), nil },
	}
}

func DownloadSticker(cfg *Config, urlStr string, stickerID int) *MediaFile {
	return fetchConfiguredMedia(cfg, newMediaSource(cfg, "sticker", stickerID, urlStr,
		cfg.PhotoHeaders,
		filepath.Join(cfg.DownloadPath, "images", fmt.Sprintf("sticker-%d.webp", stickerID))))
}

func DownloadVideo(cfg *Config, urlStr string, videoID int) *MediaFile {
	return fetchConfiguredMedia(cfg, newMediaSource(cfg, "video", videoID, urlStr,
		cfg.VideoHeaders,
		filepath.Join(cfg.DownloadPath, "videos", fmt.Sprintf("%d.mp4", videoID))))
}

func DownloadFile(cfg *Config, urlStr string, fileID int, fileName string, fileSize int) *MediaFile {
	safeName := SanitizeFilename(fileName)
	if safeName == "" {
		safeName = fmt.Sprintf("file-%d", fileID)
	}

	source := newMediaSource(cfg, "file", fileID, urlStr,
		cfg.FileHeaders,
		filepath.Join(cfg.DownloadPath, "files", fmt.Sprintf("%d-%s", fileID, safeName)))
	source.knownSize = int64(fileSize)
	return fetchConfiguredMedia(cfg, source)
}

func DownloadAudio(cfg *Config, urlStr string, audioID int) *MediaFile {
	return fetchConfiguredMedia(cfg, newMediaSource(cfg, "audio", audioID, urlStr,
		cfg.AudioHeaders,
		filepath.Join(cfg.DownloadPath, "audio", fmt.Sprintf("%d.ogg", audioID))))
}

func CountVisibleCharacters(text string) int {
	count := 0
	inTag := false
	for _, r := range text {
		if r == '<' {
			inTag = true
		} else if r == '>' {
			inTag = false
		} else if !inTag {
			count++
		}
	}
	return count
}

func TruncateMessage(text string, isCaption bool) (string, bool) {
	maxLen := 4096
	if isCaption {
		maxLen = 1024
	}

	visibleLen := CountVisibleCharacters(text)
	if visibleLen <= maxLen {
		return text, false
	}

	targetLen := maxLen - 3
	result := ""
	count := 0
	inTag := false
	var tagBuffer strings.Builder

	for _, r := range text {
		if r == '<' {
			inTag = true
			tagBuffer.Reset()
			tagBuffer.WriteRune(r)
		} else if r == '>' {
			inTag = false
			tagBuffer.WriteRune(r)
			result += tagBuffer.String()
		} else if inTag {
			tagBuffer.WriteRune(r)
		} else {
			if count >= targetLen {
				result += closeOpenTags(result) + "..."
				return result, true
			}
			result += string(r)
			count++
		}
	}

	return result, false
}

func closeOpenTags(text string) string {
	openTags := []string{}
	i := 0
	for i < len(text) {
		if i < len(text)-1 && text[i:i+2] == "</" {
			endIdx := strings.Index(text[i:], ">")
			if endIdx != -1 {
				tagName := strings.TrimSpace(text[i+2 : i+endIdx])
				if len(openTags) > 0 && openTags[len(openTags)-1] == tagName {
					openTags = openTags[:len(openTags)-1]
				}
				i += endIdx + 1
			} else {
				i++
			}
		} else if text[i] == '<' {
			endIdx := strings.Index(text[i:], ">")
			if endIdx != -1 {
				tagContent := text[i+1 : i+endIdx]
				tagName := strings.Fields(tagContent)[0]
				if !strings.HasSuffix(tagContent, "/") {
					openTags = append(openTags, tagName)
				}
				i += endIdx + 1
			} else {
				i++
			}
		} else {
			i++
		}
	}

	result := ""
	for i := len(openTags) - 1; i >= 0; i-- {
		result += "</" + openTags[i] + ">"
	}
	return result
}

func CheckAndHandleMessageLength(log *Logger, text string, isCaption bool, truncate bool) (string, bool) {
	if truncate {
		newText, wasTruncated := TruncateMessage(text, isCaption)
		if wasTruncated {
			log.Warnf("Message was truncated to fit Telegram limits")
		}
		return newText, true
	}

	maxLen := 4096
	if isCaption {
		maxLen = 1024
	}

	visibleLen := CountVisibleCharacters(text)
	if visibleLen > maxLen {
		log.Warnf("Message is too long (%d chars, max %d). Skipping send.", visibleLen, maxLen)
		return text, false
	}

	return text, true
}
