package search

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type Snapshot struct {
	engine     *Engine
	generation uint64
	loadedAt   time.Time
}

func (s *Snapshot) Engine() *Engine {
	return s.engine
}

func (s *Snapshot) Generation() uint64 {
	return s.generation
}

func (s *Snapshot) LoadedAt() time.Time {
	return s.loadedAt
}

type SnapshotManager struct {
	current  atomic.Pointer[Snapshot]
	reloadMu sync.Mutex
}

func NewSnapshotManager(
	engine *Engine,
) (*SnapshotManager, error) {
	if engine == nil {
		return nil, fmt.Errorf("nil search engine")
	}

	manager := &SnapshotManager{}

	manager.current.Store(&Snapshot{
		engine:     engine,
		generation: 1,
		loadedAt:   time.Now(),
	})

	return manager, nil
}

func (m *SnapshotManager) Current() *Snapshot {
	return m.current.Load()
}

func (m *SnapshotManager) publish(
	engine *Engine,
) *Snapshot {
	var generation uint64 = 1

	if current := m.current.Load(); current != nil {
		generation = current.generation + 1
	}

	snapshot := &Snapshot{
		engine:     engine,
		generation: generation,
		loadedAt:   time.Now(),
	}

	m.current.Store(snapshot)

	return snapshot
}

func (m *SnapshotManager) Replace(
	engine *Engine,
) (*Snapshot, error) {
	if engine == nil {
		return nil, fmt.Errorf("nil search engine")
	}

	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	return m.publish(engine), nil
}

func (m *SnapshotManager) Reload(
	path string,
	config EngineConfig,
) (*Snapshot, InitializationStats, error) {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()

	engine, stats, err := LoadEngine(path, config)

	if err != nil {
		return nil, stats, err
	}

	snapshot := m.publish(engine)

	return snapshot, stats, nil
}
