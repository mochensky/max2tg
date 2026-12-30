package src

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const SchemaVersion = 2

type Direction string

const (
	DirectionMaxToTelegram Direction = "max_to_telegram"
	DirectionTelegramToMax Direction = "telegram_to_max"
)

type StoredMessage struct {
	ID                 int64
	AccountID          int64
	MaxChatID          int64
	MaxMessageID       int64
	MaxSenderID        int64
	Direction          Direction
	TelegramChatID     int64
	TelegramMessageIDs []int64
	Continuations      []int64
	SentAt             int64
	EditedAt           int64
	DeletedAt          int64
}

func (m *StoredMessage) TelegramMessageID() int {
	if len(m.TelegramMessageIDs) == 0 {
		return 0
	}
	return int(m.TelegramMessageIDs[0])
}

const continuationPosition = 1000

type Database struct {
	db *sql.DB
}

var schema = []string{
	`CREATE TABLE accounts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		max_user_id INTEGER NOT NULL DEFAULT 0,
		first_name TEXT NOT NULL DEFAULT '',
		last_name TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	)`,
	`CREATE TABLE chats (
		account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		max_chat_id INTEGER NOT NULL,
		type TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		telegram_chat_id INTEGER NOT NULL DEFAULT 0,
		telegram_topic_id INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (account_id, max_chat_id)
	)`,
	`CREATE TABLE contacts (
		account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		max_user_id INTEGER NOT NULL,
		first_name TEXT NOT NULL DEFAULT '',
		last_name TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (account_id, max_user_id)
	)`,
	`CREATE TABLE messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		max_chat_id INTEGER NOT NULL,
		max_message_id INTEGER NOT NULL,
		max_sender_id INTEGER NOT NULL,
		direction TEXT NOT NULL,
		telegram_chat_id INTEGER NOT NULL,
		sent_at INTEGER NOT NULL,
		edited_at INTEGER NOT NULL DEFAULT 0,
		deleted_at INTEGER NOT NULL DEFAULT 0,
		UNIQUE (account_id, max_message_id)
	)`,
	`CREATE TABLE message_parts (
		message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		telegram_message_id INTEGER NOT NULL,
		PRIMARY KEY (message_id, position)
	)`,
	`CREATE INDEX message_parts_telegram_message_id ON message_parts (telegram_message_id)`,
	`CREATE INDEX messages_max_chat ON messages (account_id, max_chat_id, sent_at)`,
}

func NewDatabase(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	if err := prepareSchema(db); err != nil {
		db.Close()
		return nil, err
	}

	return &Database{db: db}, nil
}

func prepareSchema(db *sql.DB) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == SchemaVersion {
		return nil
	}
	if version > SchemaVersion {
		return fmt.Errorf("database schema version %d is newer than supported version %d, update %s", version, SchemaVersion, AppName)
	}

	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&tables); err != nil {
		return err
	}
	if tables > 0 {
		return fmt.Errorf("database was created by %s 1.x, migrate it with tools/migrate_1.5.0_to_2.0.0.py", AppName)
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, statement := range schema {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("failed to create database schema: %w", err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, SchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func unixNow() int64 {
	return time.Now().Unix()
}

func (d *Database) Account(name string) (int64, error) {
	_, err := d.db.Exec(
		`INSERT INTO accounts (name, created_at, updated_at) VALUES (?, ?, ?) ON CONFLICT (name) DO NOTHING`,
		name, unixNow(), unixNow(),
	)
	if err != nil {
		return 0, err
	}
	var id int64
	err = d.db.QueryRow(`SELECT id FROM accounts WHERE name = ?`, name).Scan(&id)
	return id, err
}

func (d *Database) UpdateAccountProfile(accountID int64, me *Me) error {
	_, err := d.db.Exec(
		`UPDATE accounts SET max_user_id = ?, first_name = ?, last_name = ?, updated_at = ? WHERE id = ?`,
		me.ID, me.FirstName, me.LastName, unixNow(), accountID,
	)
	return err
}

func (d *Database) SaveContact(accountID int64, contact Contact) error {
	_, err := d.db.Exec(
		`INSERT INTO contacts (account_id, max_user_id, first_name, last_name, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, max_user_id) DO UPDATE SET first_name = excluded.first_name, last_name = excluded.last_name, updated_at = excluded.updated_at`,
		accountID, contact.ID, contact.FirstName, contact.LastName, unixNow(),
	)
	return err
}

func (d *Database) ContactName(accountID int64, maxUserID int) (string, bool) {
	var firstName, lastName string
	err := d.db.QueryRow(
		`SELECT first_name, last_name FROM contacts WHERE account_id = ? AND max_user_id = ?`,
		accountID, maxUserID,
	).Scan(&firstName, &lastName)
	if err != nil {
		return "", false
	}
	name := strings.TrimSpace(firstName + " " + lastName)
	return name, name != ""
}

func (d *Database) SaveChat(accountID int64, chat Chat) error {
	_, err := d.db.Exec(
		`INSERT INTO chats (account_id, max_chat_id, type, title, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, max_chat_id) DO UPDATE SET type = excluded.type, title = excluded.title, updated_at = excluded.updated_at`,
		accountID, chat.ID, string(chat.Type), chat.Title, unixNow(),
	)
	return err
}

func (d *Database) ChatTitle(accountID int64, maxChatID int) (string, bool) {
	var title string
	err := d.db.QueryRow(
		`SELECT title FROM chats WHERE account_id = ? AND max_chat_id = ?`,
		accountID, maxChatID,
	).Scan(&title)
	if err != nil || strings.TrimSpace(title) == "" {
		return "", false
	}
	return title, true
}

func (d *Database) SaveChatRoute(accountID int64, route ChatRoute, title string) error {
	_, err := d.db.Exec(
		`INSERT INTO chats (account_id, max_chat_id, title, telegram_chat_id, telegram_topic_id, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, max_chat_id) DO UPDATE SET telegram_chat_id = excluded.telegram_chat_id, telegram_topic_id = excluded.telegram_topic_id, updated_at = excluded.updated_at`,
		accountID, route.MaxChatID, title, route.TelegramChatID, route.TelegramTopicID, unixNow(),
	)
	return err
}

func (d *Database) ChatRoutes(accountID int64) ([]ChatRoute, error) {
	rows, err := d.db.Query(
		`SELECT max_chat_id, telegram_chat_id, telegram_topic_id FROM chats WHERE account_id = ? AND telegram_chat_id != 0`,
		accountID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var routes []ChatRoute
	for rows.Next() {
		var route ChatRoute
		if err := rows.Scan(&route.MaxChatID, &route.TelegramChatID, &route.TelegramTopicID); err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, rows.Err()
}

func (d *Database) SaveMessage(message *StoredMessage) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = tx.QueryRow(
		`INSERT INTO messages (account_id, max_chat_id, max_message_id, max_sender_id, direction, telegram_chat_id, sent_at, edited_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, max_message_id) DO UPDATE SET
			max_chat_id = excluded.max_chat_id, max_sender_id = excluded.max_sender_id, direction = excluded.direction,
			telegram_chat_id = excluded.telegram_chat_id, sent_at = excluded.sent_at, edited_at = excluded.edited_at, deleted_at = excluded.deleted_at
		RETURNING id`,
		message.AccountID, message.MaxChatID, message.MaxMessageID, message.MaxSenderID, string(message.Direction),
		message.TelegramChatID, message.SentAt, message.EditedAt, message.DeletedAt,
	).Scan(&message.ID)
	if err != nil {
		return err
	}

	if _, err := tx.Exec(`DELETE FROM message_parts WHERE message_id = ?`, message.ID); err != nil {
		return err
	}
	for position, telegramMessageID := range message.TelegramMessageIDs {
		if _, err := tx.Exec(
			`INSERT INTO message_parts (message_id, position, telegram_message_id) VALUES (?, ?, ?)`,
			message.ID, position, telegramMessageID,
		); err != nil {
			return err
		}
	}

	for position, telegramMessageID := range message.Continuations {
		if _, err := tx.Exec(
			`INSERT INTO message_parts (message_id, position, telegram_message_id) VALUES (?, ?, ?)`,
			message.ID, continuationPosition+position, telegramMessageID,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

const messageColumns = `m.id, m.account_id, m.max_chat_id, m.max_message_id, m.max_sender_id, m.direction, m.telegram_chat_id, m.sent_at, m.edited_at, m.deleted_at`

func (d *Database) loadMessage(row *sql.Row) (*StoredMessage, error) {
	message := &StoredMessage{}
	var direction string
	err := row.Scan(
		&message.ID, &message.AccountID, &message.MaxChatID, &message.MaxMessageID, &message.MaxSenderID, &direction,
		&message.TelegramChatID, &message.SentAt, &message.EditedAt, &message.DeletedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	message.Direction = Direction(direction)

	rows, err := d.db.Query(`SELECT position, telegram_message_id FROM message_parts WHERE message_id = ? ORDER BY position`, message.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var position, telegramMessageID int64
		if err := rows.Scan(&position, &telegramMessageID); err != nil {
			return nil, err
		}
		if position >= continuationPosition {
			message.Continuations = append(message.Continuations, telegramMessageID)
			continue
		}
		message.TelegramMessageIDs = append(message.TelegramMessageIDs, telegramMessageID)
	}
	return message, rows.Err()
}

func (d *Database) MessageByMaxID(accountID int64, maxMessageID int64) (*StoredMessage, error) {
	return d.loadMessage(d.db.QueryRow(
		`SELECT `+messageColumns+` FROM messages m WHERE m.account_id = ? AND m.max_message_id = ?`,
		accountID, maxMessageID,
	))
}

func (d *Database) MessageByTelegramID(accountID int64, telegramChatID int64, telegramMessageID int64) (*StoredMessage, error) {
	return d.loadMessage(d.db.QueryRow(
		`SELECT `+messageColumns+` FROM message_parts p JOIN messages m ON m.id = p.message_id
		WHERE m.account_id = ? AND m.telegram_chat_id = ? AND p.telegram_message_id = ?`,
		accountID, telegramChatID, telegramMessageID,
	))
}

func (d *Database) MarkMessageEdited(id int64, editedAt int64) error {
	_, err := d.db.Exec(`UPDATE messages SET edited_at = ? WHERE id = ?`, editedAt, id)
	return err
}

func (d *Database) MarkMessageDeleted(id int64, deletedAt int64) error {
	_, err := d.db.Exec(`UPDATE messages SET deleted_at = ? WHERE id = ?`, deletedAt, id)
	return err
}

func (d *Database) DeleteMessage(id int64) error {
	_, err := d.db.Exec(`DELETE FROM messages WHERE id = ?`, id)
	return err
}

func (d *Database) Close() error {
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}
