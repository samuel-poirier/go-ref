//go:build integration

package integration

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/modules/rabbitmq"

	"github.com/samuel-poirier/go-ref/consumer/internal/app"
	sagaactivities "github.com/samuel-poirier/go-ref/consumer/internal/app/consumers/saga/activities"
	"github.com/samuel-poirier/go-ref/consumer/internal/app/consumers/saga/orchestrator"
	"github.com/samuel-poirier/go-ref/consumer/internal/app/service"
	"github.com/samuel-poirier/go-ref/consumer/internal/app/service/commands"
	"github.com/samuel-poirier/go-ref/consumer/internal/infra/database"
	rabbitconsumer "github.com/samuel-poirier/go-ref/consumer/internal/infra/rabbitmq/consumer"
	"github.com/samuel-poirier/go-ref/consumer/internal/repository"
	sharedconsumer "github.com/samuel-poirier/go-ref/shared/consumer"
	"github.com/samuel-poirier/go-ref/shared/outbox"
	rabbitpub "github.com/samuel-poirier/go-ref/shared/publisher/rabbitmq"
)

var (
	pool         *pgxpool.Pool
	amqpURL      string
	pgContainer  *postgres.PostgresContainer
	rqContainer  *rabbitmq.RabbitMQContainer
	relayStarted atomic.Bool
	liveService  *service.Service
)

func TestMain(m *testing.M) {
	flag.Parse()
	if !testing.Short() {
		if err := boot(); err != nil {
			shutdown()
			fmt.Fprintf(os.Stderr, "integration: %v\n", err)
			os.Exit(1)
		}
	}
	code := m.Run()
	shutdown()
	os.Exit(code)
}

func boot() error {
	fmt.Fprintf(os.Stderr, "integration: starting postgres:17-alpine and rabbitmq:4.4.1-management-alpine\n")
	ctx := context.Background()

	pg, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("demo_pub_sub"),
		postgres.WithUsername("demo"),
		postgres.WithPassword("user"),
		postgres.BasicWaitStrategies(),
	)
	if pg != nil {
		pgContainer = pg
	}
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}

	rq, err := rabbitmq.Run(ctx,
		"rabbitmq:4.4.1-management-alpine",
		rabbitmq.WithAdminUsername("guest"),
		rabbitmq.WithAdminPassword("guest"),
	)
	if rq != nil {
		rqContainer = rq
	}
	if err != nil {
		return fmt.Errorf("rabbitmq: %w", err)
	}
	amqpURL, err = rq.AmqpURL(ctx)
	if err != nil {
		return fmt.Errorf("amqp url: %w", err)
	}

	host, err := pg.Host(ctx)
	if err != nil {
		return fmt.Errorf("postgres host: %w", err)
	}
	port, err := pg.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return fmt.Errorf("postgres port: %w", err)
	}
	if err := os.Setenv("POSTGRES_HOST", host); err != nil {
		return err
	}
	if err := os.Setenv("POSTGRES_PORT", port.Port()); err != nil {
		return err
	}
	if err := os.Setenv("POSTGRES_USER", "demo"); err != nil {
		return err
	}
	if err := os.Setenv("POSTGRES_PASSWORD", "user"); err != nil {
		return err
	}
	if err := os.Setenv("POSTGRES_DB", "demo_pub_sub"); err != nil {
		return err
	}
	if err := os.Setenv("POSTGRES_SSLMODE", "disable"); err != nil {
		return err
	}
	if err := os.Unsetenv("POSTGRES_PASSWORD_FILE"); err != nil {
		return err
	}

	pool, err = database.Connect(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	// Keep the saga activity deterministic. The default simulator sleeps and fails at random.
	commands.SetProcessItemFunc(func(data string) (bool, string, string) {
		return true, "processed:" + data, ""
	})
	return nil
}

func shutdown() {
	if pool != nil {
		pool.Close()
		pool = nil
	}
	stop := testcontainers.StopTimeout(30 * time.Second)
	if pgContainer != nil {
		if err := testcontainers.TerminateContainer(pgContainer, stop); err != nil {
			fmt.Fprintf(os.Stderr, "terminate postgres: %v\n", err)
		}
	}
	if rqContainer != nil {
		if err := testcontainers.TerminateContainer(rqContainer, stop); err != nil {
			fmt.Fprintf(os.Stderr, "terminate rabbitmq: %v\n", err)
		}
	}
}

func requireStack(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	if pool == nil || amqpURL == "" {
		t.Fatal("integration stack was not started")
	}
}

func truncate(ctx context.Context, t *testing.T) {
	t.Helper()
	_, err := pool.Exec(ctx, `TRUNCATE TABLE saga_steps, saga_instances, outbox, processed_items`)
	require.NoError(t, err)
}

func countQuery(ctx context.Context, t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(ctx, query, args...).Scan(&n))
	return n
}

func quietService(t *testing.T) *service.Service {
	t.Helper()
	signal := make(chan struct{})
	go func() {
		for range signal {
		}
	}()
	return service.New(repository.New(pool), pool, signal)
}

func openAMQP(t *testing.T) *amqp.Channel {
	t.Helper()
	conn, err := amqp.Dial(amqpURL)
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Logf("close amqp connection: %v", err)
		}
	})
	ch, err := conn.Channel()
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := ch.Close(); err != nil {
			t.Logf("close amqp channel: %v", err)
		}
	})
	return ch
}

func declareQueue(t *testing.T, ch *amqp.Channel, name string) {
	t.Helper()
	_, err := ch.QueueDeclare(name, true, false, false, false, nil)
	require.NoError(t, err)
}

// startRelay runs the transactional-outbox reader and the saga consumers.
// The reader is left running for the rest of the process: cancelling it closes
// the signal channel while scheduleReads may still send, which panics.
func startRelay(t *testing.T) *service.Service {
	t.Helper()
	if liveService != nil {
		return liveService
	}
	pub := rabbitpub.NewRabbitMqPublisher(amqpURL)
	go func() {
		for {
			err := pub.Initialize(context.Background())
			if err != nil {
				time.Sleep(200 * time.Millisecond)
				continue
			}
			return
		}
	}()

	repo := repository.New(pool)
	reader := outbox.NewReader(repo, pub)
	liveService = service.New(repo, pool, reader.SignalChannel)
	reader.StartBackgroundReader(context.Background())
	relayStarted.Store(true)

	cfg := app.AppConfig{
		Hostname:                 "localhost",
		Addr:                     ":8081",
		RabbitMqConnectionString: amqpURL,
	}
	cons := rabbitconsumer.New(cfg)
	ctx := context.Background()
	go serve(ctx, cons, orchestrator.NewStartConsumer(ctx, liveService))
	go serve(ctx, cons, sagaactivities.NewProcessItemConsumer(ctx, liveService))
	go serve(ctx, cons, orchestrator.NewSucceededConsumer(ctx, liveService))
	return liveService
}

func serve(ctx context.Context, subscriber sharedconsumer.Consumer, handler sharedconsumer.ConsumerHandler) {
	messages := make(chan sharedconsumer.Message)
	var send chan<- sharedconsumer.Message = messages
	go func() {
		for msg := range messages {
			handler.Handle(msg)
		}
	}()
	for {
		err := subscriber.Subscribe(ctx, handler.GetQueueName(), &send)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			time.Sleep(200 * time.Millisecond)
		}
	}
}
