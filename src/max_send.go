package src

import (
	"fmt"
	"time"
)

const maxRequestTimeout = 15 * time.Second

func (c *Client) request(payload WebSocketPayload, opcode Opcode) (map[string]interface{}, error) {
	if !c.connection.IsConnected() {
		return nil, NewConnectionError("WebSocket not connected")
	}
	response, err := c.connection.sendAndReceive(payload, maxRequestTimeout)
	if err != nil {
		return nil, err
	}
	gotOpcode, _ := parseInt(response["opcode"])
	cmd, _ := parseInt(response["cmd"])
	if gotOpcode != int(opcode) || cmd != CmdResponse {
		return nil, NewInvalidResponseError(fmt.Sprintf("invalid response for opcode %d", opcode))
	}
	result, _ := response["payload"].(map[string]interface{})
	return result, nil
}

func (c *Client) SendMessage(chatID int, cid int64, text string, elements []orderedMap, replyTo int64, attaches []orderedMap) (Message, error) {
	payload, err := c.request(c.connection.GetRequestBuilder().SendMessage(chatID, cid, text, elements, replyTo, attaches), SEND_MESSAGE)
	if err != nil {
		return Message{}, err
	}
	data, ok := payload["message"].(map[string]interface{})
	if !ok {
		return Message{}, NewInvalidResponseError("missing message in response")
	}
	return parseMessage(data, chatID), nil
}

func (c *Client) EditMessage(chatID int, messageID int64, text string, elements []orderedMap, attaches []orderedMap) error {
	_, err := c.request(c.connection.GetRequestBuilder().EditMessage(chatID, messageID, text, elements, attaches), EDIT_MESSAGE)
	return err
}

func (c *Client) FindMessage(chatID int, messageID int64, sentAt int64) (*Message, error) {
	messages, err := c.GetMessages(chatID, 1, 1, &sentAt)
	if err != nil {
		return nil, err
	}
	for i := range messages {
		if int64(messages[i].ID) == messageID {
			return &messages[i], nil
		}
	}
	return nil, nil
}

func requestAttaches(attaches []Attachment) []orderedMap {
	var result []orderedMap
	for _, attach := range attaches {
		switch attach.Type {
		case AttachmentTypePhoto:
			result = append(result, orderedMap{{"_type", "PHOTO"}, {"photoToken", attach.PhotoToken}})
		case AttachmentTypeVideo:
			result = append(result, orderedMap{{"_type", "VIDEO"}, {"token", attach.Token}, {"videoId", MaxID(attach.VideoID)}})
		case AttachmentTypeFile:
			result = append(result, orderedMap{{"_type", "FILE"}, {"fileId", MaxID(attach.FileID)}})
		}
	}
	return result
}

func (c *Client) SendTyping(chatID int, kind string) {
	if !c.connection.IsConnected() {
		return
	}
	if err := c.connection.send(c.connection.GetRequestBuilder().Typing(chatID, kind)); err != nil {
		c.log.Debugf("Failed to send typing to chat %d: %v", chatID, err)
	}
}

func (c *Client) ReadChat(chatID int) error {
	messages, err := c.GetMessages(chatID, 1, 0, nil)
	if err != nil || len(messages) == 0 {
		return err
	}
	last := messages[len(messages)-1]
	if me := c.GetMe(); me != nil && last.SenderID == me.ID {
		return nil
	}
	_, err = c.request(c.connection.GetRequestBuilder().ReadMessage(chatID, last.ID, GetMessageTime(last)), CHAT_MARK)
	return err
}
