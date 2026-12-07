package src

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

const attachReadyTimeout = 5 * time.Minute

type MaxUpload struct {
	Name        string
	ContentType string
	Size        int64
	Open        func() (io.ReadCloser, error)
}

func encodeURIComponent(value string) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.!~*'()"
	var result strings.Builder
	for _, b := range []byte(value) {
		if strings.IndexByte(unreserved, b) != -1 {
			result.WriteByte(b)
		} else {
			fmt.Fprintf(&result, "%%%02X", b)
		}
	}
	return result.String()
}

func (c *Client) uploadRequest(method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	ua := c.config.UserAgent
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", "https://web.max.ru")
	req.Header.Set("Referer", "https://web.max.ru/")
	req.Header.Set("User-Agent", ua.UserAgent)
	if ua.AcceptLanguage != "" {
		req.Header.Set("Accept-Language", ua.AcceptLanguage)
	}
	if ua.SecChUA != "" {
		req.Header.Set("sec-ch-ua", ua.SecChUA)
		req.Header.Set("sec-ch-ua-mobile", "?0")
	}
	if ua.SecChUAPlatform != "" {
		req.Header.Set("sec-ch-ua-platform", ua.SecChUAPlatform)
	}
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	return req, nil
}

func (c *Client) doUpload(req *http.Request, size int64) ([]byte, error) {
	client, err := BuildHTTPClientWithProxy(c.config.MaxProxy, mediaTimeout(size))
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upload failed with HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (c *Client) UploadPhoto(upload MaxUpload) (orderedMap, error) {
	payload, err := c.request(c.connection.GetRequestBuilder().UploadURL(IMAGE_UPLOAD), IMAGE_UPLOAD)
	if err != nil {
		return nil, err
	}
	uploadURL, _ := payload["url"].(string)
	if uploadURL == "" {
		return nil, NewInvalidResponseError("no URL in photo upload response")
	}

	reader, pipeWriter := io.Pipe()
	writer := multipart.NewWriter(pipeWriter)
	go func() {
		err := func() error {
			header := textproto.MIMEHeader{}
			header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, strings.ReplaceAll(upload.Name, `"`, "")))
			header.Set("Content-Type", upload.ContentType)
			part, err := writer.CreatePart(header)
			if err != nil {
				return err
			}
			source, err := upload.Open()
			if err != nil {
				return err
			}
			defer source.Close()
			if _, err := io.Copy(part, source); err != nil {
				return err
			}
			return writer.Close()
		}()
		pipeWriter.CloseWithError(err)
	}()

	req, err := c.uploadRequest("POST", uploadURL, reader)
	if err != nil {
		reader.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	body, err := c.doUpload(req, upload.Size)
	reader.Close()
	if err != nil {
		return nil, err
	}

	var result struct {
		Photos map[string]struct {
			Token string `json:"token"`
		} `json:"photos"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse photo upload response: %w", err)
	}
	for _, photo := range result.Photos {
		if photo.Token != "" {
			return orderedMap{{"_type", "PHOTO"}, {"photoToken", photo.Token}}, nil
		}
	}
	return nil, NewInvalidResponseError("no token in photo upload response")
}

func (c *Client) uploadRaw(upload MaxUpload, uploadURL string) error {
	source, err := upload.Open()
	if err != nil {
		return err
	}
	defer source.Close()

	req, err := c.uploadRequest("POST", uploadURL, source)
	if err != nil {
		return err
	}
	req.ContentLength = upload.Size
	req.Header.Set("Content-Type", upload.ContentType)
	req.Header.Set("Content-Disposition", "attachment; filename="+encodeURIComponent(upload.Name))
	req.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", upload.Size-1, upload.Size))

	_, err = c.doUpload(req, upload.Size)
	return err
}

func (c *Client) uploadInfo(opcode Opcode) (map[string]interface{}, error) {
	payload, err := c.request(c.connection.GetRequestBuilder().UploadURL(opcode), opcode)
	if err != nil {
		return nil, err
	}
	info, _ := payload["info"].([]interface{})
	if len(info) == 0 {
		return nil, NewInvalidResponseError("no upload info in response")
	}
	first, ok := info[0].(map[string]interface{})
	if !ok {
		return nil, NewInvalidResponseError("invalid upload info in response")
	}
	return first, nil
}

func (c *Client) UploadFile(upload MaxUpload) (orderedMap, error) {
	info, err := c.uploadInfo(FILE_UPLOAD)
	if err != nil {
		return nil, err
	}
	fileID, _ := parseInt64(info["fileId"])
	uploadURL, _ := info["url"].(string)
	if fileID == 0 || uploadURL == "" {
		return nil, NewInvalidResponseError("invalid file upload info")
	}

	ready := c.waitAttach(fmt.Sprintf("file:%d", fileID))
	if err := c.uploadRaw(upload, uploadURL); err != nil {
		return nil, err
	}
	c.awaitAttach(ready, "file", fileID)

	return orderedMap{{"_type", "FILE"}, {"fileId", MaxID(fileID)}}, nil
}

func (c *Client) UploadVideo(upload MaxUpload) (orderedMap, error) {
	info, err := c.uploadInfo(VIDEO_UPLOAD)
	if err != nil {
		return nil, err
	}
	videoID, _ := parseInt64(info["videoId"])
	token, _ := info["token"].(string)
	uploadURL, _ := info["url"].(string)
	if videoID == 0 || uploadURL == "" {
		return nil, NewInvalidResponseError("invalid video upload info")
	}

	ready := c.waitAttach(fmt.Sprintf("video:%d", videoID))
	if err := c.uploadRaw(upload, uploadURL); err != nil {
		return nil, err
	}
	c.awaitAttach(ready, "video", videoID)

	return orderedMap{{"_type", "VIDEO"}, {"token", token}, {"videoId", MaxID(videoID)}}, nil
}

func (c *Client) waitAttach(key string) chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attachWaiters == nil {
		c.attachWaiters = map[string]chan struct{}{}
	}
	ready := make(chan struct{})
	c.attachWaiters[key] = ready
	return ready
}

func (c *Client) awaitAttach(ready chan struct{}, kind string, id int64) {
	select {
	case <-ready:
	case <-time.After(attachReadyTimeout):
		c.log.Warnf("MAX did not confirm processing of the %s %d, sending it anyway", kind, id)
	}
	c.mu.Lock()
	delete(c.attachWaiters, fmt.Sprintf("%s:%d", kind, id))
	c.mu.Unlock()
}

func (c *Client) handleAttachNotification(data map[string]interface{}) {
	payload, ok := data["payload"].(map[string]interface{})
	if !ok {
		return
	}
	keys := []string{}
	if fileID, ok := parseInt64(payload["fileId"]); ok {
		keys = append(keys, fmt.Sprintf("file:%d", fileID))
	}
	if videoID, ok := parseInt64(payload["videoId"]); ok {
		keys = append(keys, fmt.Sprintf("video:%d", videoID))
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, key := range keys {
		if ready, ok := c.attachWaiters[key]; ok {
			close(ready)
			delete(c.attachWaiters, key)
		}
	}
}
