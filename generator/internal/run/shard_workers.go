package run

import (
	"context"
	"sync"

	"github.com/MRiabov/CAD-QA/generator/internal/shared"
)

// runShardWorkers runs independent shard units through a pool of Python
// workers for one pipeline stage. Each worker starts once and takes shards from
// the queue; the first failure cancels the rest, and the returned error is the
// lowest-index shard failure so the report does not depend on the schedule.
func (e *environment) runShardWorkers(
	ctx context.Context,
	pipelineStage string,
	shards []int,
	jobs int,
	run func(ctx context.Context, worker *shared.PythonWorker, shard int) error,
) error {
	if len(shards) == 0 {
		return nil
	}
	if jobs < 1 {
		jobs = 1
	}
	if jobs > len(shards) {
		jobs = len(shards)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	position := make(map[int]int, len(shards))
	for index, shard := range shards {
		position[shard] = index
	}
	errs := make([]error, len(shards))
	var startErr error
	var startOnce sync.Once
	var wait sync.WaitGroup
	queue := make(chan int)
	for workerIndex := 0; workerIndex < jobs; workerIndex++ {
		worker := e.pythonWorker(pipelineStage)
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer func() { _ = worker.Close() }()
			if err := worker.Start(ctx); err != nil {
				startOnce.Do(func() { startErr = err })
				cancel()
				return
			}
			for shard := range queue {
				if ctx.Err() != nil {
					return
				}
				if err := run(ctx, worker, shard); err != nil {
					errs[position[shard]] = err
					cancel()
					return
				}
			}
		}()
	}
	go func() {
		defer close(queue)
		for _, shard := range shards {
			select {
			case queue <- shard:
			case <-ctx.Done():
				return
			}
		}
	}()
	wait.Wait()
	if startErr != nil {
		return startErr
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}
