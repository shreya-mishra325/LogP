package server

import (
	"context"
	"sync"
	"time"

	"browsercompute.local/runtime/internal/engine"
	"browsercompute.local/runtime/internal/protocol"
	"browsercompute.local/runtime/internal/wasm"
)

func (s *Server) startLocal(modules []*wasm.Module, slots int) error {
	executors := make(map[string]*wasm.Executor, len(modules))
	closeExecutors := func() {
		for _, executor := range executors {
			_ = executor.Close(context.Background())
		}
	}
	var kernels []string
	for _, module := range modules {
		executor, err := wasm.NewExecutor(s.ctx, module)
		if err != nil {
			closeExecutors()
			return err
		}
		executors[module.Kernel()] = executor
		kernels = append(kernels, module.Kernel())
	}
	session, err := s.engine.Join(s.ctx, slots, "", engine.WorkerOptions{Local: true}, kernels...)
	if err != nil {
		closeExecutors()
		return err
	}
	done := make(chan struct{})
	s.localDone = done
	go func() {
		defer close(done)
		defer closeExecutors()
		s.runLocal(session, executors, slots)
	}()
	return nil
}

func (s *Server) runLocal(session engine.Session, executors map[string]*wasm.Executor, slots int) {
	ctx, cancel := context.WithCancel(s.ctx)
	var tasks sync.WaitGroup
	defer func() {
		cancel()
		tasks.Wait()
		_ = s.engine.Update(s.ctx, session.ID, engine.Update{Type: "leave"})
	}()

	var heartbeat *time.Ticker
	var ticks <-chan time.Time
	done := make(chan engine.Update)
	running := make(map[string]context.CancelFunc, slots)
	send := func(u engine.Update) bool { return s.engine.Update(ctx, session.ID, u) == nil }
	ready := func() bool { return send(engine.Update{Type: "ready", Slots: slots - len(running)}) }

	for {
		select {
		case <-ctx.Done():
			return
		case <-session.Done:
			return
		case <-ticks:
			if !send(engine.Update{Type: "heartbeat"}) {
				return
			}
		case msg := <-session.Out:
			switch p := msg.Payload.(type) {
			case protocol.Welcome:
				heartbeat = time.NewTicker(time.Duration(p.Heartbeat) * time.Millisecond)
				defer heartbeat.Stop()
				ticks = heartbeat.C
				if !ready() {
					return
				}
			case protocol.Assignment:
				if len(running) >= slots {
					return
				}
				attempt, stop := context.WithTimeout(ctx, time.Duration(p.Deadline)*time.Millisecond)
				running[p.LeaseID] = stop
				tasks.Add(1)
				go func() {
					defer tasks.Done()
					data, err := executors[p.Kernel].Render(attempt, p.Params)
					update := engine.Update{Type: "result", Lease: p.Lease, Data: data}
					if err != nil {
						update.Type = "task_error"
					}
					select {
					case done <- update:
					case <-ctx.Done():
					}
				}()
			case protocol.Cancel:
				if stop := running[p.LeaseID]; stop != nil {
					stop()
				}
			}
		case result := <-done:
			id := result.Lease.LeaseID
			running[id]()
			delete(running, id)
			if !send(result) || !ready() {
				return
			}
		}
	}
}
