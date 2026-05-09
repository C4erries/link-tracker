package transporterrors

const (
	CodeBadRequest = "bad_request"
	CodeInternal   = "internal_error"

	ScrapperCodeChatAlreadyExists  = "chat_already_exists"
	ScrapperCodeChatNotFound       = "chat_not_found"
	ScrapperCodeLinkAlreadyTracked = "link_already_tracked"
	ScrapperCodeLinkNotFound       = "link_not_found"
	ScrapperCodeLinkUnsupported    = "link_unsupported_source"
	ScrapperCodeTagAlreadyExists   = "tag_already_exists"
	ScrapperCodeTagEmpty           = "tag_empty"
	ScrapperCodeTagNotFound        = "tag_not_found"
)
