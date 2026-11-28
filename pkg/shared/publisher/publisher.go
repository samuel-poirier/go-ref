package publisher

import (
	"context"
	"encoding/json"
	"reflect"
)

type Publisher interface {
	Initialize(context.Context) error
	Publish(ctx context.Context, message MessageEnvelope) error
	Close()
}

type MessageEnvelope struct {
	QueueName string
	Metadata  []byte
	Message   []byte
}

func NewMessageEnvelope[T any](message T) (MessageEnvelope, error) {
	queueName := reflect.TypeOf(message).Name()

	metadata := make(map[string]string)
	metadata["queueName"] = queueName

	metadataJSON, _ := json.Marshal(metadata)

	payloadJSON, err := json.Marshal(message)

	return MessageEnvelope{
		Message:   payloadJSON,
		QueueName: queueName,
		Metadata:  metadataJSON,
	}, err
}
