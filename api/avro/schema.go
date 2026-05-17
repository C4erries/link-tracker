package avro

import _ "embed"

//go:embed link_update_event.avsc
var LinkUpdateEventSchema string

//go:embed raw_link_update_event.avsc
var RawLinkUpdateEventSchema string

//go:embed processed_link_update_event.avsc
var ProcessedLinkUpdateEventSchema string
