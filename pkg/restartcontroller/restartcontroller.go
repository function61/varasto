// Wrapper for running a restartable fn. it gets its restart signal via context cancellation
package restartcontroller

import (
	"context"
	"errors"
	"log/slog"
)

type Controller struct {
	restart chan any
	log     *slog.Logger
}

func New(logger *slog.Logger) *Controller {
	return &Controller{
		restart: make(chan any),
		log:     logger,
	}
}

// returns immediately
func (r *Controller) Restart() error {
	select {
	case r.restart <- nil:
		return nil
	default:
		return errors.New("unable to send restart signal - runner busy or exited?")
	}
}

func (r *Controller) Run(ctx context.Context, run func(ctx context.Context) error) error {
	stopped := make(chan error)

	var cancelFn context.CancelFunc

	start := func() {
		var subCtx context.Context
		subCtx, cancelFn = context.WithCancel(ctx)

		go func() {
			stopped <- run(subCtx)
		}()
	}

	start()

	for {
		select {
		case <-r.restart:
			r.log.Info("stopping due to restart request")

			cancelFn()

			if err := <-stopped; err != nil {
				r.log.Error("stopped but with error (will start anyway)", "err", err)
			} else {
				r.log.Info("graceful stop; starting")
			}

			start()
		case err := <-stopped:
			return err
		}
	}
}
