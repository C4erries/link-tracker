package scrapper

import "errors"

var (
	ErrRepositoryNil     = errors.New("scrapper repository is nil")
	ErrChatAlreadyExists = errors.New("chat already exists")
	ErrChatNotFound      = errors.New("chat not found")
	ErrLinkAlreadyExists = errors.New("link already tracked")
	ErrLinkNotFound      = errors.New("link not found")
)
