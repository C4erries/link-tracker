package client

type IncomingMessage struct {
	ChatID   int64
	Text     string
	UpdateID int
}

type OutgoingMessage struct {
	ChatID int64
	Text   string
}
