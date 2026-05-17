package kafkaconsumer

import "errors"

var (
	ErrKafkaMessageNil       = errors.New("kafka message is nil")
	ErrEventUnmarshalFailed  = errors.New("event unmarshal failed")
	ErrEventValidationFailed = errors.New("event validation failed")
)

func IsPermanentMessageError(err error) bool {
	return errors.Is(err, ErrEventUnmarshalFailed) ||
		errors.Is(err, ErrEventValidationFailed) ||
		errors.Is(err, ErrKafkaMessageNil)
}
