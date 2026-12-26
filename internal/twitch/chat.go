package twitch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxMessage is how many characters a chat message may have.
const MaxMessage = 500

var (
	ErrChatNotGranted = errors.New("signing in again is needed to write in the chat")
	ErrMessageEmpty   = errors.New("the message is empty")
	ErrMessageTooLong = errors.New("the message is too long")
)

// SentMessage tells what became of a message.
type SentMessage struct {
	ID   string `json:"id"`
	Sent bool   `json:"sent"`
	// Reason is why it was not sent: a drop_reason code of Twitch, such as
	// "slow_mode" or "followers_only_mode", or "forbidden". Twitch may add some.
	Reason string `json:"reason"`
	Detail string `json:"detail"` // the same for people, in English, or empty
}

// SendMessage writes in the chat of a channel, for the user. A message that Twitch
// does not let through is not an error: see SentMessage. After an error that is not
// about the message or the session, nobody knows whether it was sent, so nothing
// tries again.
func (s *Service) SendMessage(ctx context.Context, channelID, text string) (sent SentMessage, err error) {
	if !idPattern.MatchString(channelID) {
		return sent, fmt.Errorf("%w: channel", ErrInvalid)
	}
	if text, err = cleanMessage(text); err != nil {
		return sent, err
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, me user) error {
		if !me.canChat() {
			return ErrChatNotGranted
		}
		sent, err = s.provider.client.sendMessage(ctx, t, me.ID, channelID, text)
		return err
	})
	return sent, err
}

// cleanMessage makes one line of a text, which may have been dictated or pasted.
func cleanMessage(text string) (string, error) {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, "")))
	switch {
	case text == "":
		return "", ErrMessageEmpty
	case utf8.RuneCountInString(text) > MaxMessage:
		return "", ErrMessageTooLong
	}
	return text, nil
}

func (c *client) sendMessage(ctx context.Context, t Token, me, channelID, text string) (SentMessage, error) {
	var answer list[struct {
		ID   string `json:"message_id"`
		Sent bool   `json:"is_sent"`
		Drop *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"drop_reason"`
	}]
	err := c.helixPost(ctx, t, "/chat/messages", map[string]string{
		"broadcaster_id": channelID, "sender_id": me, "message": text,
	}, &answer)
	switch {
	case errors.Is(err, errForbidden):
		return SentMessage{Reason: "forbidden"}, nil
	case errors.Is(err, errTooLarge):
		return SentMessage{}, ErrMessageTooLong
	case err != nil:
		return SentMessage{}, err
	case len(answer.Data) != 1:
		return SentMessage{}, errors.New("incomplete answer about the message")
	}
	message := answer.Data[0]
	sent := SentMessage{ID: message.ID, Sent: message.Sent}
	if !message.Sent && message.Drop != nil {
		sent.Reason, sent.Detail = message.Drop.Code, message.Drop.Message
	}
	return sent, nil
}
