package src

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxTelegramRetryDelay = time.Minute
	telegramMediaGroupMax = 10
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
	limiter        *telegramLimiter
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
		limiter:        botLimiter(cfg.TelegramAPIURL, botToken),
		log:            log,
	}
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

type TelegramAPIError struct {
	Method      string
	Code        int
	Description string
}

func (e *TelegramAPIError) Error() string {
	return fmt.Sprintf("%s: telegram API error %d: %s", e.Method, e.Code, e.Description)
}

func isTelegramError(err error, description string) bool {
	var apiErr *TelegramAPIError
	return errors.As(err, &apiErr) && strings.Contains(strings.ToLower(apiErr.Description), description)
}

type MediaReadError struct {
	Err error
}

func (e *MediaReadError) Error() string {
	return fmt.Sprintf("failed to read media: %v", e.Err)
}

func (e *MediaReadError) Unwrap() error {
	return e.Err
}

func IsMediaReadError(err error) bool {
	var mediaErr *MediaReadError
	return errors.As(err, &mediaErr)
}

type telegramRequest struct {
	method     string
	chatID     int64
	cost       int
	params     map[string]interface{}
	form       func(writer *multipart.Writer) error
	bestEffort bool
}

type telegramResponse struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (s *TelegramSender) retryDelay(failures int) time.Duration {
	if failures > 16 {
		return maxTelegramRetryDelay
	}
	return min(s.baseRetryDelay*time.Duration(1<<uint(failures-1)), maxTelegramRetryDelay)
}

func (s *TelegramSender) call(req telegramRequest, result interface{}) error {
	var payload []byte
	if req.form == nil {
		data, err := json.Marshal(req.params)
		if err != nil {
			return err
		}
		payload = data
	}

	failures, mediaFailures := 0, 0
	for {
		s.limiter.wait(req.chatID, req.cost)

		startTime := time.Now()
		status, body, err := s.post(req, payload)
		if err == nil {
			var resp telegramResponse
			if jsonErr := json.Unmarshal(body, &resp); jsonErr != nil {
				err = fmt.Errorf("%s: invalid Telegram response (HTTP %d): %w", req.method, status, jsonErr)
			} else if resp.OK {
				s.log.Debugf("%s completed in %v", req.method, time.Since(startTime))
				if result == nil || len(resp.Result) == 0 {
					return nil
				}
				return json.Unmarshal(resp.Result, result)
			} else {
				code := resp.ErrorCode
				if code == 0 {
					code = status
				}
				apiErr := &TelegramAPIError{Method: req.method, Code: code, Description: resp.Description}
				if code == http.StatusTooManyRequests {
					wait := time.Duration(max(resp.Parameters.RetryAfter, 1)) * time.Second
					s.limiter.pause(wait)
					s.log.Warnf("Rate limited by Telegram on %s, all requests of the bot wait %v", req.method, wait)
					if req.bestEffort {
						return apiErr
					}
					continue
				}
				if code < http.StatusInternalServerError {
					return apiErr
				}
				err = apiErr
			}
		}

		if IsMediaReadError(err) {
			mediaFailures++
			if mediaFailures >= s.maxRetries {
				return fmt.Errorf("%s failed after %d attempts: %w", req.method, mediaFailures, err)
			}
			delay := s.retryDelay(mediaFailures)
			s.log.Warnf("Retrying %s (attempt %d/%d) after %v: %v", req.method, mediaFailures+1, s.maxRetries, delay, err)
			time.Sleep(delay)
			continue
		}

		if req.bestEffort {
			return err
		}
		failures++
		delay := s.retryDelay(failures)
		s.log.Warnf("Telegram is not available, retrying %s in %v (attempt %d): %v", req.method, delay, failures+1, err)
		time.Sleep(delay)
	}
}

func (s *TelegramSender) post(req telegramRequest, payload []byte) (int, []byte, error) {
	var resp *http.Response
	var err error
	if req.form != nil {
		resp, err = s.postMultipart(s.apiURL(req.method), req.form)
	} else {
		resp, err = s.httpClient.Post(s.apiURL(req.method), "application/json", bytes.NewReader(payload))
	}
	if err != nil {
		return 0, nil, hideRequestURL(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, hideRequestURL(err)
	}
	return resp.StatusCode, body, nil
}

func hideRequestURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return fmt.Errorf("%s request failed: %w", urlErr.Op, urlErr.Err)
	}
	return err
}

func (s *TelegramSender) postMultipart(url string, build func(writer *multipart.Writer) error) (*http.Response, error) {
	reader, pipeWriter := io.Pipe()
	writer := multipart.NewWriter(pipeWriter)
	contentType := writer.FormDataContentType()

	done := make(chan error, 1)
	go func() {
		err := build(writer)
		if err == nil {
			err = writer.Close()
		}
		pipeWriter.CloseWithError(err)
		done <- err
	}()

	resp, err := s.uploadClient.Post(url, contentType, reader)
	reader.Close()
	if buildErr := <-done; IsMediaReadError(buildErr) {
		if resp != nil {
			resp.Body.Close()
		}
		return nil, buildErr
	}
	return resp, err
}

type mediaReader struct {
	reader io.Reader
}

func (r mediaReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if err != nil && err != io.EOF {
		err = &MediaReadError{Err: err}
	}
	return n, err
}

func writeMediaPart(writer *multipart.Writer, fieldName string, file *MediaFile) error {
	part, err := writer.CreateFormFile(fieldName, file.Name)
	if err != nil {
		return err
	}

	reader, err := file.Open()
	if err != nil {
		return &MediaReadError{Err: err}
	}
	defer reader.Close()

	_, err = io.Copy(part, mediaReader{reader: reader})
	return err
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

func writeRoute(writer *multipart.Writer, route *ChatRoute, replyToMessageID *int) {
	writer.WriteField("chat_id", fmt.Sprintf("%d", route.TelegramChatID))
	if route.TelegramTopicID > 0 {
		writer.WriteField("message_thread_id", fmt.Sprintf("%d", route.TelegramTopicID))
	}
	if replyToMessageID != nil {
		writeReplyParameters(writer, *replyToMessageID)
	}
}

type sentMessage struct {
	MessageID int `json:"message_id"`
}

func (s *TelegramSender) CreateForumTopic(chatID int64, name string) (int, error) {
	name = strings.Join(strings.Fields(name), " ")
	if runes := []rune(name); len(runes) > 128 {
		name = string(runes[:128])
	}
	if name == "" {
		name = "MAX"
	}

	var result struct {
		MessageThreadID int `json:"message_thread_id"`
	}
	err := s.call(telegramRequest{
		method: "createForumTopic",
		params: map[string]interface{}{"chat_id": chatID, "name": name},
	}, &result)
	if err != nil {
		return 0, err
	}
	if result.MessageThreadID == 0 {
		return 0, fmt.Errorf("createForumTopic: Telegram returned no topic ID")
	}

	s.log.Infof("Created forum topic '%s' with ID %d in chat %d", name, result.MessageThreadID, chatID)
	return result.MessageThreadID, nil
}

func (s *TelegramSender) CheckAutoTopicsChat() {
	chatID := s.config.AutoTopicsChatID
	if chatID == 0 {
		return
	}

	var result struct {
		Title   string `json:"title"`
		IsForum bool   `json:"is_forum"`
	}
	err := s.call(telegramRequest{
		method:     "getChat",
		params:     map[string]interface{}{"chat_id": chatID},
		bestEffort: true,
	}, &result)
	if err != nil {
		s.log.Warnf("Auto topics chat %d is not available: %v", chatID, err)
		return
	}

	if !result.IsForum {
		s.log.Warnf("Topics are not enabled in auto topics chat %d (%s), new topics cannot be created", chatID, result.Title)
		return
	}

	s.log.Infof("Auto topics enabled in chat %d (%s)", chatID, result.Title)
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

	params := map[string]interface{}{
		"chat_id":    route.TelegramChatID,
		"text":       processedText,
		"parse_mode": "HTML",
	}
	if route.TelegramTopicID > 0 {
		params["message_thread_id"] = route.TelegramTopicID
	}
	if replyToMessageID != nil {
		params["reply_parameters"] = replyParameters(*replyToMessageID)
	}

	var result sentMessage
	if err := s.call(telegramRequest{method: "sendMessage", chatID: route.TelegramChatID, cost: 1, params: params}, &result); err != nil {
		return 0, err
	}
	return result.MessageID, nil
}

func (s *TelegramSender) MediaBatches(files []*MediaFile) [][]*MediaFile {
	var visual, documents []*MediaFile
	for _, file := range files {
		if s.getMediaType(file) == "document" {
			documents = append(documents, file)
		} else {
			visual = append(visual, file)
		}
	}

	var batches [][]*MediaFile
	for _, group := range [][]*MediaFile{visual, documents} {
		for len(group) > 0 {
			size := min(len(group), telegramMediaGroupMax)
			batches = append(batches, group[:size])
			group = group[size:]
		}
	}
	return batches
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

	media := make([]map[string]string, len(files))
	for i, file := range files {
		media[i] = map[string]string{
			"type":  s.getMediaType(file),
			"media": fmt.Sprintf("attach://file%d", i),
		}
	}
	if len(media) > 0 && caption != "" {
		media[0]["caption"] = caption
		media[0]["parse_mode"] = "HTML"
	}
	mediaJSON, err := json.Marshal(media)
	if err != nil {
		return nil, err
	}

	var result []sentMessage
	err = s.call(telegramRequest{
		method: "sendMediaGroup",
		chatID: route.TelegramChatID,
		cost:   len(files),
		form: func(writer *multipart.Writer) error {
			writeRoute(writer, route, replyToMessageID)
			writer.WriteField("media", string(mediaJSON))
			for i, file := range files {
				if err := writeMediaPart(writer, fmt.Sprintf("file%d", i), file); err != nil {
					return err
				}
			}
			return nil
		},
	}, &result)
	if err != nil {
		return nil, err
	}

	messageIDs := make([]int, len(result))
	for i, message := range result {
		messageIDs[i] = message.MessageID
	}
	return messageIDs, nil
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

	var result sentMessage
	err := s.call(telegramRequest{
		method: "sendAudio",
		chatID: route.TelegramChatID,
		cost:   1,
		form: func(writer *multipart.Writer) error {
			writeRoute(writer, route, replyToMessageID)
			if caption != "" {
				writer.WriteField("caption", caption)
				writer.WriteField("parse_mode", "HTML")
			}
			return writeMediaPart(writer, "audio", file)
		},
	}, &result)
	if err != nil {
		return 0, err
	}
	return result.MessageID, nil
}

func (s *TelegramSender) SendVoice(file *MediaFile, maxChatID int, replyToMessageID *int, duration int) (int, error) {
	route := s.FindRoute(maxChatID)
	if route == nil {
		return 0, fmt.Errorf("no route found for MAX chat ID %d", maxChatID)
	}

	var result sentMessage
	err := s.call(telegramRequest{
		method: "sendVoice",
		chatID: route.TelegramChatID,
		cost:   1,
		form: func(writer *multipart.Writer) error {
			writeRoute(writer, route, replyToMessageID)
			if duration > 0 {
				writer.WriteField("duration", fmt.Sprintf("%d", duration/1000))
			}
			return writeMediaPart(writer, "voice", file)
		},
	}, &result)
	if err != nil {
		return 0, err
	}
	return result.MessageID, nil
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

	err := s.call(telegramRequest{
		method: "editMessageText",
		chatID: chatID,
		cost:   1,
		params: map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
			"text":       processedText,
			"parse_mode": "HTML",
		},
	}, nil)
	if isTelegramError(err, "message is not modified") {
		return nil
	}
	return err
}

func (s *TelegramSender) EditMessageCaption(chatID int64, messageID int, caption string) error {
	if caption != "" {
		processedCaption, shouldSend := s.checkLength(caption, true)
		if !shouldSend {
			return fmt.Errorf("caption too long and truncation disabled")
		}
		caption = processedCaption
	}

	err := s.call(telegramRequest{
		method: "editMessageCaption",
		chatID: chatID,
		cost:   1,
		params: map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
			"caption":    caption,
			"parse_mode": "HTML",
		},
	}, nil)
	if isTelegramError(err, "message is not modified") {
		return nil
	}
	return err
}

func (s *TelegramSender) DeleteMessage(chatID int64, messageID int) error {
	err := s.call(telegramRequest{
		method: "deleteMessage",
		params: map[string]interface{}{
			"chat_id":    chatID,
			"message_id": messageID,
		},
	}, nil)
	if isTelegramError(err, "message to delete not found") {
		return nil
	}
	return err
}

func (s *TelegramSender) OpenFile(fileID string) (io.ReadCloser, int64, error) {
	var result struct {
		FilePath string `json:"file_path"`
		FileSize int64  `json:"file_size"`
	}
	if err := s.call(telegramRequest{method: "getFile", params: map[string]interface{}{"file_id": fileID}}, &result); err != nil {
		return nil, 0, err
	}

	if filepath.IsAbs(result.FilePath) {
		file, err := os.Open(result.FilePath)
		if err != nil {
			return nil, 0, err
		}
		return file, result.FileSize, nil
	}

	fileURL := fmt.Sprintf("%s/file/bot%s/%s", s.config.TelegramAPIURL, s.botToken, result.FilePath)
	fileResp, err := s.uploadClient.Get(fileURL)
	if err != nil {
		return nil, 0, hideRequestURL(err)
	}
	if fileResp.StatusCode != http.StatusOK {
		fileResp.Body.Close()
		return nil, 0, fmt.Errorf("failed to download file from Telegram: HTTP %d", fileResp.StatusCode)
	}
	size := result.FileSize
	if fileResp.ContentLength > 0 {
		size = fileResp.ContentLength
	}
	return fileResp.Body, size, nil
}

func (s *TelegramSender) SendDebugMessage(text string, userID int64) error {
	if userID == 0 || strings.TrimSpace(text) == "" {
		return nil
	}
	return s.call(telegramRequest{
		method:     "sendMessage",
		chatID:     userID,
		cost:       1,
		params:     map[string]interface{}{"chat_id": userID, "text": text},
		bestEffort: true,
	}, nil)
}
