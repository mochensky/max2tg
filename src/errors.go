package src

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidUserAgent = fmt.Errorf("user agent cannot be empty")
)

var sessionErrorCodes = map[string]bool{
	"login.token":    true,
	"login.blocked":  true,
	"login.flood":    true,
	"user.not.found": true,
}

type ServerError struct {
	Code             string
	Message          string
	LocalizedMessage string
}

func (e *ServerError) Error() string {
	message := e.LocalizedMessage
	if message == "" {
		message = e.Message
	}
	if e.Code == "" {
		return fmt.Sprintf("server error: %s", message)
	}
	if message == "" {
		return fmt.Sprintf("server error (%s)", e.Code)
	}
	return fmt.Sprintf("server error (%s): %s", e.Code, message)
}

type AuthenticationError struct {
	Code    string
	Message string
}

func (e *AuthenticationError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("authentication error: %s", e.Message)
	}
	return fmt.Sprintf("authentication error (%s): %s", e.Code, e.Message)
}

func IsAuthenticationError(err error) bool {
	var authErr *AuthenticationError
	return errors.As(err, &authErr)
}

func newServerError(payload interface{}) *ServerError {
	data, _ := payload.(map[string]interface{})
	err := &ServerError{}
	if data != nil {
		err.Code, _ = data["error"].(string)
		err.Message, _ = data["message"].(string)
		err.LocalizedMessage, _ = data["localizedMessage"].(string)
	}
	return err
}

func NewConnectionError(message string) error {
	return fmt.Errorf("connection error: %s", message)
}

func NewInvalidResponseError(message string) error {
	return fmt.Errorf("invalid response: %s", message)
}

func NewInvalidTokenError(code, message string) error {
	return &AuthenticationError{Code: code, Message: message}
}

func NewTimeoutError(message string) error {
	return fmt.Errorf("timeout error: %s", message)
}
