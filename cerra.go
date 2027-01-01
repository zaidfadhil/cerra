package cerra

import (
	"context"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type Backend interface {
	Enqueue(task *Task) error
	Dequeue() (*Task, error)
	Close() error
}

type Queue struct {
	sync.Mutex
	Backend      Backend
	group        *routineGroup
	quit         chan struct{}
	ready        chan struct{}
	stop         sync.Once
	maxWorkerNum int
	handleFuncs  []func(context.Context, *Task) error

	activeWorkers atomic.Uint32
}

func NewQueue(backend Backend, workers int) *Queue {
	if workers <= 0 {
		workers = runtime.NumCPU() * 2
	}
	return &Queue{
		Backend:      backend,
		group:        newRoutineGroup(),
		quit:         make(chan struct{}),
		ready:        make(chan struct{}, 1),
		maxWorkerNum: workers,
	}
}

func (q *Queue) Enqueue(t *Task) error {
	return q.Backend.Enqueue(t)
}

func (q *Queue) UpdateMaxWorkerNum(num int) {
	if num != 0 {
		q.Lock()
		q.maxWorkerNum = num
		q.Unlock()
		q.schedule()
	}
}

func (q *Queue) Close() {
	q.stop.Do(func() {
		if err := q.Backend.Close(); err != nil {
			log.Println(err)
		}
		close(q.quit)
	})
	q.group.Wait()
}

func (q *Queue) AddHandler(handler func(context.Context, *Task) error) {
	q.Lock()
	defer q.Unlock()

	q.handleFuncs = append(q.handleFuncs, handler)
}

func (q *Queue) Start() {
	q.group.Run(func() {
		q.start()
	})
}

func (q *Queue) start() {
	tasks := make(chan *Task, 1)
	ctx := context.Background()

	for {
		q.schedule()
		select {
		case <-q.ready:
		case <-q.quit:
			return
		}

		q.group.Run(func() {
			for {
				task, err := q.Backend.Dequeue()
				if err != nil {
					select {
					case <-q.quit:
						close(tasks)
						return
					case <-time.After(time.Second):
					}
				}

				if task != nil {
					tasks <- task
					return
				}

				select {
				case <-q.quit:
					close(tasks)
					return
				default:
				}
			}
		})

		task, ok := <-tasks
		if !ok {
			return
		}

		q.activeWorkers.Add(1)
		q.group.Run(func() {
			q.runFunc(ctx, task)
		})
	}
}

func (q *Queue) schedule() {
	q.Lock()
	defer q.Unlock()

	if int(q.activeWorkers.Load()) >= q.maxWorkerNum {
		return
	}

	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// runFunc executes handlers with a cooperative context timeout.
// Tasks with a zero or negative Timeout fall back to DefaultTaskTimeout so a
// zero-value Task struct does not immediately receive an expired context.
func (q *Queue) runFunc(ctx context.Context, t *Task) {
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = DefaultTaskTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer func() {
		q.activeWorkers.Add(^uint32(0))
		q.schedule()
		cancel()
	}()

	q.Lock()
	handlers := make([]func(context.Context, *Task) error, len(q.handleFuncs))
	copy(handlers, q.handleFuncs)
	q.Unlock()

	for _, f := range handlers {
		if err := f(ctx, t); err != nil {
			if t.RetryCount == 0 {
				log.Printf("cerra task error: %v", err)
			} else {
				log.Printf("cerra task error: %v. retry: %v/%v", err, t.RetryCount, t.RetryLimit)
			}

			if t.RetryLimit > 0 && t.RetryCount != t.RetryLimit {
				t.RetryCount++
				if err = q.Enqueue(t); err != nil {
					log.Printf("cerra task retry error: %v. retries: %v/%v", err, t.RetryCount, t.RetryLimit)
				}
			}
			return
		}
	}
}
