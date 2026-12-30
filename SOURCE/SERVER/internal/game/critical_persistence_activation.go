package game

import (
	"errors"
	"fmt"
	"log"
)

// WithCriticalPersistence enables nonblocking critical persistence: every
// command and tick write is submitted to a bounded worker pool instead of
// running on the World goroutine. The store must provide the certified
// atomic adapters for every aggregate form; NewWorld fails otherwise.
func WithCriticalPersistence(workers, capacity int) WorldOption {
	return func(w *World) {
		w.criticalPersistenceWorkers = workers
		w.criticalPersistenceCapacity = capacity
	}
}

var errCriticalPersistenceStoreUnsupported = errors.New(
	"critical persistence requires a store with every certified write form")

func (w *World) startCriticalPersistence() error {
	if w.cluster != nil && w.cluster.owner != nil {
		w.criticalWrites = w.cluster.owner
		w.cluster.enter(w)
		return nil
	}
	if w.criticalPersistenceWorkers <= 0 {
		return nil
	}
	backend, ok := w.store.(criticalStore)
	if !ok {
		return errCriticalPersistenceStoreUnsupported
	}
	queue, err := newCriticalPersistence(backend, w.criticalPersistenceWorkers, w.criticalPersistenceCapacity)
	if err != nil {
		return fmt.Errorf("critical persistence: %w", err)
	}
	queue.now = w.now
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	w.criticalWrites.activeWorld = w
	if w.guildVersioning && w.cluster == nil {
		w.criticalWrites.versioned = w
	}
	if w.cluster != nil {
		w.cluster.owner = w.criticalWrites
		w.cluster.enter(w)
	}
	log.Printf("critical persistence: %d worker(s), capacity %d",
		w.criticalPersistenceWorkers, w.criticalPersistenceCapacity)
	return nil
}
