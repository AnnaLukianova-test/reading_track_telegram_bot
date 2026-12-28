package bot

import "strings"

type Message struct {
	ChatID    int64
	UserID    int64
	FirstName string
	LastName  string
	Username  string
	Text      string
}

func (msg Message) profileName() string {
	name := strings.TrimSpace(strings.TrimSpace(msg.FirstName) + " " + strings.TrimSpace(msg.LastName))
	if name == "" {
		name = strings.TrimSpace(msg.Username)
	}
	if name == "" {
		return "user"
	}
	return name
}
