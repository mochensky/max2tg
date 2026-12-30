package src

const (
	WEBSOCKET_URL = "wss://api.oneme.ru/websocket"
)

type WebSocketPayload map[string]interface{}

type Opcode int32

const (
	PING                 Opcode = 1
	INIT                 Opcode = 6
	AUTH                 Opcode = 19
	SYNC_ASSETS          Opcode = 27
	GET_CONTACTS         Opcode = 32
	GET_PRESENCE         Opcode = 35
	GET_CHATS            Opcode = 48
	GET_MESSAGES         Opcode = 49
	CHAT_MARK            Opcode = 50
	SEND_MESSAGE         Opcode = 64
	TYPING               Opcode = 65
	DELETE_MESSAGE       Opcode = 66
	EDIT_MESSAGE         Opcode = 67
	SUBSCRIBE_CHAT       Opcode = 75
	IMAGE_UPLOAD         Opcode = 80
	VIDEO_UPLOAD         Opcode = 82
	GET_VIDEO            Opcode = 83
	FILE_UPLOAD          Opcode = 87
	GET_FILE             Opcode = 88
	ON_MESSAGE           Opcode = 128
	NOTIF_ATTACH         Opcode = 136
	ON_MESSAGES_DELETE   Opcode = 142
	GET_STORIES          Opcode = 208
	GET_STORIES_PREVIEWS Opcode = 209
	SYNC_FOLDERS         Opcode = 272
	SYNC_BANNERS         Opcode = 302
)

const (
	CmdRequest  = 0
	CmdResponse = 1
	CmdError    = 3
)

type MessageStatus int32

const (
	MessageStatusNORMAL  MessageStatus = 0
	MessageStatusEDITED  MessageStatus = 1
	MessageStatusREMOVED MessageStatus = 2
)

type AttachmentType string

const (
	AttachmentTypeControl     AttachmentType = "control"
	AttachmentTypeAudio       AttachmentType = "audio"
	AttachmentTypeFile        AttachmentType = "file"
	AttachmentTypePhoto       AttachmentType = "photo"
	AttachmentTypeVideo       AttachmentType = "video"
	AttachmentTypeSticker     AttachmentType = "sticker"
	AttachmentTypeContact     AttachmentType = "contact"
	AttachmentTypeLocation    AttachmentType = "location"
	AttachmentTypeShare       AttachmentType = "share"
	AttachmentTypePoll        AttachmentType = "poll"
	AttachmentTypeMusic       AttachmentType = "music"
	AttachmentTypeCall        AttachmentType = "call"
	AttachmentTypeKeyboard    AttachmentType = "inline_keyboard"
	AttachmentTypeStoryReply  AttachmentType = "story_reply"
	AttachmentTypeWidget      AttachmentType = "widget"
	AttachmentTypeApp         AttachmentType = "app"
	AttachmentTypeUnsupported AttachmentType = "unsupported"
)

const (
	AttachmentsWithSender     = "with_sender"
	AttachmentsOnlyAttachment = "only_attachment"
	AttachmentsOnlyNote       = "only_note"
)

const videoTypeNote = 1

type ChatType string

const (
	ChatTypeChat    ChatType = "chat"
	ChatTypeChannel ChatType = "channel"
	ChatTypeGroup   ChatType = "group"
)

type MessageType string

const (
	MessageTypeText    MessageType = "text"
	MessageTypeVoice   MessageType = "voice"
	MessageTypeSticker MessageType = "sticker"
	MessageTypeGif     MessageType = "gif"
)
