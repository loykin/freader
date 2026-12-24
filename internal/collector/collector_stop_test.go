package collector

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loykin/freader/internal/store"
	"github.com/loykin/freader/internal/watcher"

	"github.com/stretchr/testify/require"
)

// slowLoadStore keeps the watcher callback inside Load long enough for Stop to run,
// and records whether the store was closed in the meantime.
type slowLoadStore struct {
	store.Store
	loading         chan struct{}
	once            sync.Once
	closed          atomic.Bool
	closedDuringUse atomic.Bool
	loadDone        chan struct{}
}

func (s *slowLoadStore) Load(id, strategy string) (int64, bool, error) {
	s.once.Do(func() {
		close(s.loading)
		time.Sleep(200 * time.Millisecond)
		s.closedDuringUse.Store(s.closed.Load())
		close(s.loadDone)
	})
	return 0, false, nil
}

func (s *slowLoadStore) Close() error {
	s.closed.Store(true)
	return s.Store.Close()
}

func newStopTestCollector(t *testing.T) *Collector {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.log"), []byte("line\n"), 0o644))

	cfg := Config{}
	cfg.Default()
	cfg.Include = []string{filepath.Join(dir, "*.log")}
	cfg.StoreOffsets = true
	cfg.DBPath = filepath.Join(t.TempDir(), "offsets.db")
	cfg.WorkerCount = 1
	cfg.PollInterval = 10 * time.Millisecond
	cfg.Separator = "\n"
	cfg.FingerprintStrategy = watcher.FingerprintStrategyChecksumSeparator
	cfg.FingerprintSize = 1

	c, err := NewCollector(cfg)
	require.NoError(t, err)
	return c
}

func TestCollectorStop_WaitsForWatcherBeforeClosingStore(t *testing.T) {
	c := newStopTestCollector(t)
	s := &slowLoadStore{Store: c.offsetDB, loading: make(chan struct{}), loadDone: make(chan struct{})}
	c.offsetDB = s

	c.Start()
	select {
	case <-s.loading:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not discover the file")
	}
	c.Stop()

	<-s.loadDone
	require.False(t, s.closedDuringUse.Load(), "offset store was closed while the watcher was still using it")
}

func TestCollectorStop_WithoutStartReturns(t *testing.T) {
	c := newStopTestCollector(t)
	done := make(chan struct{})
	go func() {
		c.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop blocked although the collector was never started")
	}
}
