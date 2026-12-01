package crawler

import (
	"context"
	"time"
)

type TaskFrontier interface {
	// Discovery operations.
	Push(context.Context, CrawlTask) (bool, error)

	PushBatch(context.Context, []CrawlTask) (int, error)

	Seen(context.Context, string) (bool, error)

	Discovered(context.Context) (int, error)

	OriginDiscovered(context.Context, string) (int, error)

	// Queue operations.
	Len(context.Context) (int, error)

	Empty(context.Context) (bool, error)

	Capacity() int

	// Task scheduling.
	Claim(
		context.Context,
		time.Time,
		[]string,
	) (CrawlTask, bool, error)

	NextReadyAt(
		context.Context,
		[]string,
	) (time.Time, bool, error)

	// Task lifecycle operations.
	Complete(context.Context, string) error

	Fail(context.Context, string, error) error

	Block(context.Context, string, string) error

	ScheduleRetry(
		context.Context,
		string,
		time.Time,
		error,
	) error

	Release(context.Context, string) error

	Recover(context.Context) (int, error)

	Close() error
}
