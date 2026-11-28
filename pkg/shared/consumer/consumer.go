package consumer

import "context"

type Consumer interface {
	Subscribe(ctx context.Context, queueName string, msgChan *chan<- Message) error
}

type ConsumerHandler interface {
	GetQueueName() string
	Handle(message Message)
}

type Message struct {
	Data        []byte
	Redelivered bool
	Headers     map[string]any
	Ack         func() error
	Nack        func(requeue bool) error
	Context     context.Context // Trace context for log correlation
}
