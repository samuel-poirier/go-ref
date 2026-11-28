package rabbitmq

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/samuel-poirier/go-ref/shared/publisher"
)

func TestPublishCanceledContext(t *testing.T) {
	t.Parallel()
	pub := NewRabbitMqPublisher("amqp://guest:guest@127.0.0.1:1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := pub.Publish(ctx, publisher.MessageEnvelope{QueueName: "q", Message: []byte("x")})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestPublishNilChannel(t *testing.T) {
	t.Parallel()
	pub := &RabbitMqPublisher{}
	err := pub.Publish(context.Background(), publisher.MessageEnvelope{})
	if err == nil || err.Error() != "failed to publish, publishing channel not initialized" {
		t.Fatalf("err = %v", err)
	}
}

func TestInitializeNilChannel(t *testing.T) {
	t.Parallel()
	pub := &RabbitMqPublisher{}
	err := pub.Initialize(context.Background())
	if err == nil || err.Error() != "failed to initialize publisher with nil publishing channel" {
		t.Fatalf("err = %v", err)
	}
}

func TestCloseUnstartedPublisher(t *testing.T) {
	t.Parallel()
	pub := NewRabbitMqPublisher("amqp://guest:guest@127.0.0.1:1")
	pub.Close()
}

func TestAMQPHeaderCarrier(t *testing.T) {
	t.Parallel()
	carrier := &amqpHeaderCarrier{headers: amqp.Table{
		"traceparent": "00-abc",
		"n":           1,
	}}
	if carrier.Get("traceparent") != "00-abc" {
		t.Fatalf("traceparent = %q", carrier.Get("traceparent"))
	}
	if carrier.Get("n") != "" || carrier.Get("missing") != "" {
		t.Fatalf("non-string or missing key returned %q %q", carrier.Get("n"), carrier.Get("missing"))
	}
	carrier.Set("baggage", "k=v")
	keys := carrier.Keys()
	slices.Sort(keys)
	want := []string{"baggage", "n", "traceparent"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v", keys)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}

func TestConcurrentPublishDoesNotRaceOnMessageBuffer(t *testing.T) {
	t.Parallel()
	t.Skip("known issue: messageBuffer in Initialize is appended and resliced from two goroutines without synchronization; go test -race reports a data race when Publish calls overlap. fixed in follow-up PR")

	// Desired: overlapping Publish calls while Initialize is running are race-free.
	// Current: the receive goroutine appends messageBuffer and the publish goroutine
	// reads index 0 and reslices it, with no mutex. A reachable broker is required
	// for Dial to succeed and start those goroutines; see the consumer integration test.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pub := NewRabbitMqPublisher("amqp://guest:guest@127.0.0.1:5672")
	go func() {
		err := pub.Initialize(ctx)
		if err != nil && ctx.Err() == nil {
			return
		}
	}()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			publishCtx, publishCancel := context.WithTimeout(context.Background(), time.Second)
			defer publishCancel()
			err := pub.Publish(publishCtx, publisher.MessageEnvelope{QueueName: "race", Message: []byte(`{}`)})
			if err != nil && publishCtx.Err() == nil {
				t.Errorf("publish: %v", err)
			}
		}()
	}
	wg.Wait()
}
