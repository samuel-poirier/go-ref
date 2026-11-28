//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/samuel-poirier/go-ref/consumer/internal/app/consumers/saga/orchestrator"
	"github.com/samuel-poirier/go-ref/consumer/internal/app/service"
	"github.com/samuel-poirier/go-ref/consumer/internal/app/service/commands"
	"github.com/samuel-poirier/go-ref/events"
	sharedconsumer "github.com/samuel-poirier/go-ref/shared/consumer"
)

func TestIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	requireStack(t)
	ctx := t.Context()

	t.Run("create processed item commits row and outbox", func(t *testing.T) {
		truncate(ctx, t)
		const data = "commit-me"
		svc := quietService(t)
		err := svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			return s.CreateProcessedItem(ctx, commands.CreateProcessedItemCommand{Data: data})
		})
		require.NoError(t, err)

		require.Equal(t, 1, countQuery(ctx, t,
			`SELECT count(*) FROM processed_items WHERE processed_data = $1`, data))
		require.Equal(t, 1, countQuery(ctx, t,
			`SELECT count(*) FROM outbox WHERE convert_from(payload, 'UTF8') LIKE $1`, "%"+data+"%"))

		var payload, metadata []byte
		err = pool.QueryRow(ctx, `
			SELECT payload, metadata FROM outbox
			WHERE convert_from(payload, 'UTF8') LIKE $1`, "%"+data+"%").Scan(&payload, &metadata)
		require.NoError(t, err)

		var event events.DataProcessedEvent
		require.NoError(t, json.Unmarshal(payload, &event))
		require.Equal(t, data, event.Data)
		require.NotEmpty(t, event.ID)

		var meta map[string]string
		require.NoError(t, json.Unmarshal(metadata, &meta))
		require.Equal(t, "DataProcessedEvent", meta["queueName"])
	})

	t.Run("validation failure writes nothing", func(t *testing.T) {
		truncate(ctx, t)
		svc := quietService(t)
		err := svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			return s.CreateProcessedItem(ctx, commands.CreateProcessedItemCommand{})
		})
		require.Error(t, err)
		require.Equal(t, 0, countQuery(ctx, t, `SELECT count(*) FROM processed_items`))
		require.Equal(t, 0, countQuery(ctx, t, `SELECT count(*) FROM outbox`))
	})

	t.Run("unit of work rolls back item and outbox", func(t *testing.T) {
		truncate(ctx, t)
		const data = "rolled-back"
		svc := quietService(t)
		err := svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			if err := s.CreateProcessedItem(ctx, commands.CreateProcessedItemCommand{Data: data}); err != nil {
				return err
			}
			return errors.New("forced failure")
		})
		require.ErrorContains(t, err, "forced failure")
		require.Equal(t, 0, countQuery(ctx, t,
			`SELECT count(*) FROM processed_items WHERE processed_data = $1`, data))
		require.Equal(t, 0, countQuery(ctx, t, `SELECT count(*) FROM outbox`))
	})

	t.Run("duplicate saga message is acked", func(t *testing.T) {
		truncate(ctx, t)
		const data = "duplicate-me"
		svc := quietService(t)
		var id uuid.UUID
		err := svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			var createErr error
			id, createErr = s.SagaCreate(ctx, commands.SagaCreateCommand{Data: data})
			return createErr
		})
		require.NoError(t, err)
		require.NotEqual(t, uuid.Nil, id)

		body, err := json.Marshal(events.StartItemSagaCommand{SagaID: id.String(), Data: data})
		require.NoError(t, err)
		var acks, nacks, requeues int
		msg := sharedconsumer.Message{
			Data:    body,
			Context: ctx,
			Ack: func() error {
				acks++
				return nil
			},
			Nack: func(requeue bool) error {
				nacks++
				if requeue {
					requeues++
				}
				return nil
			},
		}
		handler := orchestrator.NewStartConsumer(ctx, svc)
		handler.Handle(msg)
		handler.Handle(msg)

		require.Equal(t, 2, acks)
		require.Equal(t, 0, nacks)
		require.Equal(t, 0, requeues)
		require.Equal(t, "processing", sagaStatus(ctx, t, id))
		require.Equal(t, 1, countQuery(ctx, t,
			`SELECT count(*) FROM saga_steps WHERE saga_id = $1 AND step_name = $2`,
			id, events.StepProcessItem))
		require.Equal(t, "pending", sagaStepStatus(ctx, t, id, events.StepProcessItem))
	})

	truncate(ctx, t)
	svc := startRelay(t)

	t.Run("outbox relay publishes to rabbitmq", func(t *testing.T) {
		const data = "relay-me"
		ch := openAMQP(t)
		declareQueue(t, ch, "DataProcessedEvent")
		if _, err := ch.QueuePurge("DataProcessedEvent", false); err != nil {
			t.Fatalf("purge queue: %v", err)
		}
		deliveries, err := ch.Consume("DataProcessedEvent", "relay-test", true, false, false, false, nil)
		require.NoError(t, err)

		err = svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			return s.CreateProcessedItem(ctx, commands.CreateProcessedItemCommand{Data: data})
		})
		require.NoError(t, err)

		var body []byte
		select {
		case delivery := <-deliveries:
			body = delivery.Body
		case <-time.After(20 * time.Second):
			t.Fatalf("timed out waiting for DataProcessedEvent; outbox=%d",
				countQuery(ctx, t, `SELECT count(*) FROM outbox`))
		}
		var event events.DataProcessedEvent
		require.NoError(t, json.Unmarshal(body, &event))
		require.Equal(t, data, event.Data)
		require.NotEmpty(t, event.ID)

		require.Eventually(t, func() bool {
			return countQuery(ctx, t,
				`SELECT count(*) FROM outbox WHERE convert_from(payload, 'UTF8') LIKE $1`,
				"%"+data+"%") == 0
		}, 10*time.Second, 100*time.Millisecond)
	})

	t.Run("saga happy path", func(t *testing.T) {
		const data = "saga-happy"
		var id uuid.UUID
		err := svc.RunWithUnitOfWork(ctx, func(s service.Service) error {
			var createErr error
			id, createErr = s.SagaCreate(ctx, commands.SagaCreateCommand{Data: data})
			return createErr
		})
		require.NoError(t, err)

		deadline := time.Now().Add(30 * time.Second)
		completed := false
		for time.Now().Before(deadline) {
			if sagaStatus(ctx, t, id) == "processed-succeeded" &&
				sagaStepStatus(ctx, t, id, events.StepProcessItem) == "succeeded" {
				completed = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !completed {
			t.Fatalf("saga %s did not complete: %s", id, sagaDebug(ctx, id))
		}

		require.Equal(t, 0, countQuery(ctx, t,
			`SELECT count(*) FROM outbox WHERE convert_from(payload, 'UTF8') LIKE $1`,
			"%"+id.String()+"%"))
		require.Equal(t, 1, countQuery(ctx, t, `SELECT count(*) FROM saga_steps WHERE saga_id = $1`, id))
	})
}

func sagaStatus(ctx context.Context, t *testing.T, id uuid.UUID) string {
	t.Helper()
	var status string
	err := pool.QueryRow(ctx, `SELECT status FROM saga_instances WHERE id = $1`, id).Scan(&status)
	if err != nil {
		return ""
	}
	return status
}

func sagaStepStatus(ctx context.Context, t *testing.T, id uuid.UUID, step string) string {
	t.Helper()
	var status string
	err := pool.QueryRow(ctx, `
		SELECT status FROM saga_steps WHERE saga_id = $1 AND step_name = $2`, id, step).Scan(&status)
	if err != nil {
		return ""
	}
	return status
}

func sagaDebug(ctx context.Context, id uuid.UUID) string {
	var status string
	err := pool.QueryRow(ctx, `SELECT status FROM saga_instances WHERE id = $1`, id).Scan(&status)
	var steps int
	stepErr := pool.QueryRow(ctx, `SELECT count(*) FROM saga_steps WHERE saga_id = $1`, id).Scan(&steps)
	var outboxN int
	outErr := pool.QueryRow(ctx, `SELECT count(*) FROM outbox`).Scan(&outboxN)
	return fmt.Sprintf("status=%s statusErr=%v steps=%d stepErr=%v outbox=%d outboxErr=%v",
		status, err, steps, stepErr, outboxN, outErr)
}
