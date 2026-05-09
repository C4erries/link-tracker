package scrapper

import "errors"

var (
	ErrRepositoryNil         = errors.New("scrapper repository is nil")
	ErrChatAlreadyExists     = errors.New("chat already exists")
	ErrChatNotFound          = errors.New("chat not found")
	ErrLinkAlreadyExists     = errors.New("link already tracked")
	ErrLinkNotFound          = errors.New("link not found")
	ErrLinkUnsupportedSource = errors.New("link source is unsupported")
	ErrTagAlreadyExists      = errors.New("tag already exists")
	ErrTagEmpty              = errors.New("tag is empty")
	ErrTagNotFound           = errors.New("tag not found")
)
