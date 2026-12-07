package src

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type TelegramSender struct {
	botToken       string
	routes         []ChatRoute
	maxRetries     int
	baseRetryDelay time.Duration
	config         *Config
	httpClient     *http.Client
	uploadClient   *http.Client
	routesMu       sync.RWMutex
	autoRouteMu    sync.Mutex
	log            *Logger
}

func NewTelegramSender(botToken string, routes []ChatRoute, cfg *Config) *TelegramSender {
	log := cfg.Logger("telegram")
	tgProxy := GetTelegramProxy(cfg)
	httpClient, err := BuildHTTPClientWithProxy(tgProxy, 30*time.Second)
	if err != nil {
		log.Warnf("Failed to configure Telegram proxy, using direct connection: %v", err)
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	if tgProxy != nil {
		log.Infof("Telegram HTTP client configured with SOCKS5 proxy %s:%d", tgProxy.Host, tgProxy.Port)
	}

	uploadTimeout := mediaTimeout(cfg.GetTelegramFileSizeLimit())
	uploadClient, err := BuildHTTPClientWithProxy(tgProxy, uploadTimeout)
	if err != nil {
		uploadClient = &http.Client{Timeout: uploadTimeout}
	}

	return &TelegramSender{
		botToken:       botToken,
		routes:         append([]ChatRoute{}, routes...),
		maxRetries:     cfg.MaxRetries,
		baseRetryDelay: cfg.BaseRetryDelay,
		config:         cfg,
		httpClient:     httpClient,
		uploadClient:   uploadClient,
		log:            log,
	}
}

type RateLimitError struct {
	RetryAfter int
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited, retry after %d seconds", e.RetryAfter)
}

func isRateLimitError(body string) (*RateLimitError, bool) {
	var resp struct {
		OK          bool   `json:"ok"`
		ErrorCode   int    `json:"error_code"`
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		return nil, false
	}
	if resp.ErrorCode == 429 {
		retryAfter := resp.Parameters.RetryAfter
		return &RateLimitError{RetryAfter: retryAfter + 1}, true
	}
	return nil, false
}

func (s *TelegramSender) checkLength(text string, isCaption bool) (string, bool) {
	return CheckAndHandleMessageLength(s.log, text, isCaption, s.config.TruncateLongMessages)
}

func (s *TelegramSender) apiURL(method string) string {
	return fmt.Sprintf("%s/bot%s/%s", s.config.TelegramAPIURL, s.botToken, method)
}

func (s *TelegramSender) FindRoute(maxChatID int) *ChatRoute {
	s.routesMu.RLock()
	defer s.routesMu.RUnlock()
	for i := range s.routes {
		if s.routes[i].MaxChatID == maxChatID {
			route := s.routes[i]
			return &route
		}
	}
	return nil
}

func (s *TelegramSender) FindTelegramRoute(chatID int64, topicID int) *ChatRoute {
	s.routesMu.RLock()
	defer s.routesMu.RUnlock()
	for i := range s.routes {
		if s.routes[i].TelegramChatID == chatID && s.routes[i].TelegramTopicID == topicID {
			route := s.routes[i]
			return &route
		}
	}
	return nil
}

func (s *TelegramSender) GetRoutes() []ChatRoute {
	s.routesMu.RLock()
	defer s.routesMu.RUnlock()
	return append([]ChatRoute{}, s.routes...)
}

func (s *TelegramSender) AddRoutes(routes []ChatRoute) {
	s.routesMu.Lock()
	defer s.routesMu.Unlock()
	for _, route := range routes {
		exists := false
		for _, current := range s.routes {
			if current.MaxChatID == route.MaxChatID {
				exists = true
				break
			}
		}
		if !exists {
			s.routes = append(s.routes, route)
		}
	}
}

func (s *TelegramSender) CreateAutoRoute(maxChatID int, title string) (*ChatRoute, error) {
	s.autoRouteMu.Lock()
	defer s.autoRouteMu.Unlock()

	if route := s.FindRoute(maxChatID); route != nil {
		return route, nil
	}

	topicName := title
	if s.config.Formatter != nil {
		topicName = s.config.Formatter.TopicTitle(title, maxChatID)
	}

	topicID, err := s.CreateForumTopic(s.config.AutoTopicsChatID, topicName)
	if err != nil {
		return nil, err
	}

	route := ChatRoute{
		MaxChatID:       maxChatID,
		TelegramChatID:  s.config.AutoTopicsChatID,
		TelegramTopicID: topicID,
	}

	s.routesMu.Lock()
	s.routes = append(s.routes, route)
	s.routesMu.Unlock()

	return &route, nil
}

func (s *TelegramSender) CreateForumTopic(chatID int64, name string) (int, error) {
	name = strings.Join(strings.Fields(name), " ")
	if runes := []rune(name); len(runes) > 128 {
		name = string(runes[:128])
	}
	if name == "" {
		name = "MAX"
	}

	payload := map[string]interface{}{
		"chat_id": chatID,
		"name":    name,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying CreateForumTopic (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		resp, err := s.httpClient.Post(s.apiURL("createForumTopic"), "application/json", bytes.NewReader(jsonData))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden {
			return 0, fmt.Errorf("telegram API error: %s", string(body))
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK     bool `json:"ok"`
			Result struct {
				MessageThreadID int `json:"message_thread_id"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK || result.Result.MessageThreadID == 0 {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		s.log.Infof("Created forum topic '%s' with ID %d in chat %d", name, result.Result.MessageThreadID, chatID)
		return result.Result.MessageThreadID, nil
	}

	return 0, fmt.Errorf("failed to create forum topic after %d attempts: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) CheckAutoTopicsChat() {
	chatID := s.config.AutoTopicsChatID
	if chatID == 0 {
		return
	}

	jsonData, err := json.Marshal(map[string]interface{}{"chat_id": chatID})
	if err != nil {
		return
	}

	resp, err := s.httpClient.Post(s.apiURL("getChat"), "application/json", bytes.NewReader(jsonData))
	if err != nil {
		s.log.Warnf("Failed to check auto topics chat %d: %v", chatID, err)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			Title   string `json:"title"`
			IsForum bool   `json:"is_forum"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &result); err != nil || !result.OK {
		s.log.Warnf("Auto topics chat %d is not available: %s", chatID, string(body))
		return
	}

	if !result.Result.IsForum {
		s.log.Warnf("Topics are not enabled in auto topics chat %d (%s), new topics cannot be created", chatID, result.Result.Title)
		return
	}

	s.log.Infof("Auto topics enabled in chat %d (%s)", chatID, result.Result.Title)
}

func (s *TelegramSender) SendMessage(text string, maxChatID int, replyToMessageID *int) (int, error) {
	route := s.FindRoute(maxChatID)
	if route == nil {
		return 0, fmt.Errorf("no route found for MAX chat ID %d", maxChatID)
	}

	processedText, shouldSend := s.checkLength(text, false)
	if !shouldSend {
		return 0, fmt.Errorf("message too long and truncation disabled")
	}
	text = processedText

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying SendMessage (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		startTime := time.Now()

		url := s.apiURL("sendMessage")
		payload := map[string]interface{}{
			"chat_id":    route.TelegramChatID,
			"text":       text,
			"parse_mode": "HTML",
		}
		if route.TelegramTopicID > 0 {
			payload["message_thread_id"] = route.TelegramTopicID
		}
		if replyToMessageID != nil {
			payload["reply_parameters"] = replyParameters(*replyToMessageID)
		}

		jsonData, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}

		resp, err := s.httpClient.Post(url, "application/json", bytes.NewReader(jsonData))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK     bool `json:"ok"`
			Result struct {
				MessageID int `json:"message_id"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		s.log.Debugf("Message sent in %v", time.Since(startTime))
		return result.Result.MessageID, nil
	}

	return 0, fmt.Errorf("failed to send message after %d retries: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) SendMediaGroup(files []*MediaFile, caption string, maxChatID int, replyToMessageID *int) ([]int, error) {
	route := s.FindRoute(maxChatID)
	if route == nil {
		return nil, fmt.Errorf("no route found for MAX chat ID %d", maxChatID)
	}

	if caption != "" {
		processedCaption, shouldSend := s.checkLength(caption, true)
		if !shouldSend {
			return nil, fmt.Errorf("caption too long and truncation disabled")
		}
		caption = processedCaption
	}

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying SendMediaGroup (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		startTime := time.Now()

		url := s.apiURL("sendMediaGroup")
		resp, err := s.postMultipart(url, func(writer *multipart.Writer) error {
			writer.WriteField("chat_id", fmt.Sprintf("%d", route.TelegramChatID))
			if route.TelegramTopicID > 0 {
				writer.WriteField("message_thread_id", fmt.Sprintf("%d", route.TelegramTopicID))
			}
			if caption != "" {
				writer.WriteField("caption", caption)
				writer.WriteField("parse_mode", "HTML")
			}
			if replyToMessageID != nil {
				writeReplyParameters(writer, *replyToMessageID)
			}

			media := []map[string]string{}
			for i, file := range files {
				media = append(media, map[string]string{
					"type":  s.getMediaType(file),
					"media": fmt.Sprintf("attach://file%d", i),
				})
			}

			if len(media) > 0 {
				media[0]["caption"] = caption
				media[0]["parse_mode"] = "HTML"
			}

			mediaJSON, _ := json.Marshal(media)
			writer.WriteField("media", string(mediaJSON))

			for i, file := range files {
				if err := writeMediaPart(writer, fmt.Sprintf("file%d", i), file); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK     bool `json:"ok"`
			Result []struct {
				MessageID int `json:"message_id"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		messageIDs := make([]int, len(result.Result))
		for i, r := range result.Result {
			messageIDs[i] = r.MessageID
		}

		s.log.Debugf("Media group sent in %v", time.Since(startTime))
		return messageIDs, nil
	}

	return nil, fmt.Errorf("failed to send media group after %d attempts: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) SendAudio(file *MediaFile, caption string, maxChatID int, replyToMessageID *int) (int, error) {
	route := s.FindRoute(maxChatID)
	if route == nil {
		return 0, fmt.Errorf("no route found for MAX chat ID %d", maxChatID)
	}

	if caption != "" {
		processedCaption, shouldSend := s.checkLength(caption, true)
		if !shouldSend {
			return 0, fmt.Errorf("caption too long and truncation disabled")
		}
		caption = processedCaption
	}

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying SendAudio (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		startTime := time.Now()

		endpoint := "sendAudio"
		fieldName := "audio"

		url := s.apiURL(endpoint)
		resp, err := s.postMultipart(url, func(writer *multipart.Writer) error {
			writer.WriteField("chat_id", fmt.Sprintf("%d", route.TelegramChatID))
			if route.TelegramTopicID > 0 {
				writer.WriteField("message_thread_id", fmt.Sprintf("%d", route.TelegramTopicID))
			}
			if caption != "" {
				writer.WriteField("caption", caption)
				writer.WriteField("parse_mode", "HTML")
			}
			if replyToMessageID != nil {
				writeReplyParameters(writer, *replyToMessageID)
			}

			return writeMediaPart(writer, fieldName, file)
		})
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK     bool `json:"ok"`
			Result struct {
				MessageID int `json:"message_id"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		s.log.Debugf("Audio sent in %v", time.Since(startTime))
		return result.Result.MessageID, nil
	}

	return 0, fmt.Errorf("failed to send audio after %d retries: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) SendVoice(file *MediaFile, maxChatID int, replyToMessageID *int, duration int) (int, error) {
	route := s.FindRoute(maxChatID)
	if route == nil {
		return 0, fmt.Errorf("no route found for MAX chat ID %d", maxChatID)
	}

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying SendVoice (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		startTime := time.Now()

		url := s.apiURL("sendVoice")
		resp, err := s.postMultipart(url, func(writer *multipart.Writer) error {
			writer.WriteField("chat_id", fmt.Sprintf("%d", route.TelegramChatID))
			if route.TelegramTopicID > 0 {
				writer.WriteField("message_thread_id", fmt.Sprintf("%d", route.TelegramTopicID))
			}
			if replyToMessageID != nil {
				writeReplyParameters(writer, *replyToMessageID)
			}
			if duration > 0 {
				writer.WriteField("duration", fmt.Sprintf("%d", duration/1000))
			}

			return writeMediaPart(writer, "voice", file)
		})
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK     bool `json:"ok"`
			Result struct {
				MessageID int `json:"message_id"`
			} `json:"result"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		s.log.Debugf("Voice sent in %v", time.Since(startTime))
		return result.Result.MessageID, nil
	}

	return 0, fmt.Errorf("failed to send voice after %d retries: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) postMultipart(url string, build func(writer *multipart.Writer) error) (*http.Response, error) {
	reader, pipeWriter := io.Pipe()
	writer := multipart.NewWriter(pipeWriter)
	contentType := writer.FormDataContentType()

	go func() {
		err := build(writer)
		if err == nil {
			err = writer.Close()
		}
		pipeWriter.CloseWithError(err)
	}()

	resp, err := s.uploadClient.Post(url, contentType, reader)
	reader.Close()
	return resp, err
}

func replyParameters(messageID int) map[string]interface{} {
	return map[string]interface{}{
		"message_id":                  messageID,
		"allow_sending_without_reply": true,
	}
}

func writeReplyParameters(writer *multipart.Writer, messageID int) {
	data, _ := json.Marshal(replyParameters(messageID))
	writer.WriteField("reply_parameters", string(data))
}

func writeMediaPart(writer *multipart.Writer, fieldName string, file *MediaFile) error {
	part, err := writer.CreateFormFile(fieldName, file.Name)
	if err != nil {
		return err
	}

	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()

	_, err = io.Copy(part, reader)
	return err
}

func (s *TelegramSender) getMediaType(file *MediaFile) string {
	ext := strings.ToLower(filepath.Ext(file.Name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		if file.Size > s.config.GetTelegramPhotoSizeLimit() {
			return "document"
		}
		return "photo"
	case ".mp4", ".avi", ".mov", ".mkv":
		return "video"
	default:
		return "document"
	}
}

func (s *TelegramSender) EditMessageText(chatID int64, messageID int, text string) error {
	processedText, shouldSend := s.checkLength(text, false)
	if !shouldSend {
		return fmt.Errorf("message too long and truncation disabled")
	}
	text = processedText

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying EditMessageText (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		url := s.apiURL("editMessageText")

		payload := map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
			"text":       text,
			"parse_mode": "HTML",
		}

		jsonData, err := json.Marshal(payload)
		if err != nil {
			return err
		}

		resp, err := s.httpClient.Post(url, "application/json", bytes.NewReader(jsonData))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		return nil
	}

	return fmt.Errorf("failed to edit message after %d attempts: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) EditMessageCaption(chatID int64, messageID int, caption string) error {
	if caption != "" {
		processedCaption, shouldSend := s.checkLength(caption, true)
		if !shouldSend {
			return fmt.Errorf("caption too long and truncation disabled")
		}
		caption = processedCaption
	}

	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying EditMessageCaption (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		url := s.apiURL("editMessageCaption")

		payload := map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
			"caption":    caption,
			"parse_mode": "HTML",
		}

		jsonData, err := json.Marshal(payload)
		if err != nil {
			return err
		}

		resp, err := s.httpClient.Post(url, "application/json", bytes.NewReader(jsonData))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		return nil
	}

	return fmt.Errorf("failed to edit message caption after %d attempts: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) DeleteMessage(chatID int64, messageID int) error {
	var lastErr error

	for attempt := 0; attempt < s.maxRetries; attempt++ {
		if attempt > 0 {
			retryDelay := s.baseRetryDelay * time.Duration(1<<uint(attempt-1))
			s.log.Warnf("Retrying DeleteMessage (attempt %d/%d) after %v: %v", attempt+1, s.maxRetries, retryDelay, lastErr)
			time.Sleep(retryDelay)
		}

		url := s.apiURL("deleteMessage")

		payload := map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
		}

		jsonData, err := json.Marshal(payload)
		if err != nil {
			return err
		}

		resp, err := s.httpClient.Post(url, "application/json", bytes.NewReader(jsonData))
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)

		if resp.StatusCode == http.StatusTooManyRequests {
			if rateLimitErr, ok := isRateLimitError(string(body)); ok {
				s.log.Warnf("Rate limited by Telegram, waiting %d seconds", rateLimitErr.RetryAfter)
				time.Sleep(time.Duration(rateLimitErr.RetryAfter) * time.Second)
				lastErr = rateLimitErr
				continue
			}
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("telegram API error: %s", string(body))
			continue
		}

		var result struct {
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			lastErr = err
			continue
		}

		if !result.OK {
			lastErr = fmt.Errorf("telegram API returned not OK")
			continue
		}

		return nil
	}

	return fmt.Errorf("failed to delete message after %d attempts: %w", s.maxRetries, lastErr)
}

func (s *TelegramSender) OpenFile(fileID string) (io.ReadCloser, int64, error) {
	jsonData, err := json.Marshal(map[string]interface{}{"file_id": fileID})
	if err != nil {
		return nil, 0, err
	}
	resp, err := s.httpClient.Post(s.apiURL("getFile"), "application/json", bytes.NewReader(jsonData))
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			FilePath string `json:"file_path"`
			FileSize int64  `json:"file_size"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, 0, fmt.Errorf("failed to parse Telegram response (HTTP %d): %w", resp.StatusCode, err)
	}
	if !result.OK {
		return nil, 0, fmt.Errorf("telegram API error: %s", result.Description)
	}

	if filepath.IsAbs(result.Result.FilePath) {
		file, err := os.Open(result.Result.FilePath)
		if err != nil {
			return nil, 0, err
		}
		return file, result.Result.FileSize, nil
	}

	fileURL := fmt.Sprintf("%s/file/bot%s/%s", s.config.TelegramAPIURL, s.botToken, result.Result.FilePath)
	fileResp, err := s.uploadClient.Get(fileURL)
	if err != nil {
		return nil, 0, err
	}
	if fileResp.StatusCode != http.StatusOK {
		fileResp.Body.Close()
		return nil, 0, fmt.Errorf("failed to download file from Telegram: HTTP %d", fileResp.StatusCode)
	}
	size := result.Result.FileSize
	if fileResp.ContentLength > 0 {
		size = fileResp.ContentLength
	}
	return fileResp.Body, size, nil
}

func (s *TelegramSender) SendDebugMessage(text string, userID int64) error {
	if userID == 0 || strings.TrimSpace(text) == "" {
		return nil
	}
	url := s.apiURL("sendMessage")

	payload := map[string]interface{}{
		"chat_id": userID,
		"text":    text,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	resp, err := s.httpClient.Post(url, "application/json", bytes.NewReader(jsonData))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("failed to parse Telegram response (HTTP %d): %w", resp.StatusCode, err)
	}
	if !result.OK {
		return fmt.Errorf("Telegram rejected debug message: %s", result.Description)
	}
	return nil
}
