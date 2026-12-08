package retrieval

import "context"

type cancellationCheckpoint struct {
	ctx         context.Context
	iteration   uint64
	cancellable bool
}

func newCancellationCheckpoint(
	ctx context.Context,
) cancellationCheckpoint {
	return cancellationCheckpoint{
		ctx:         ctx,
		cancellable: ctx.Done() != nil,
	}
}

func (c *cancellationCheckpoint) Check() error {
	if !c.cancellable {
		return nil
	}

	c.iteration++

	if c.iteration&cancellationCheckMask != 0 {
		return nil
	}

	return c.ctx.Err()
}
