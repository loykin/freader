package tailer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/loykin/freader/internal/file_tracker"
	"github.com/loykin/freader/internal/watcher"
)

// Readers used again and again at the same time must not share a buffer.
func TestReadOnceConcurrentReadersKeepTheirOwnLines(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		path := filepath.Join(dir, fmt.Sprint(i))
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		id, err := file_tracker.GetFileIDFromPath(path)
		if err != nil {
			t.Fatal(err)
		}
		tracker := file_tracker.New()
		tracker.Add(id, path, watcher.FingerprintStrategyDeviceAndInode, 0)
		reader := &TailReader{FileId: id, Separator: "\n", FileManager: tracker}
		want := strings.Repeat(string(rune('a'+i)), 60)
		wg.Add(1)
		go func() {
			defer wg.Done()
			foreign, total := 0, 0
			for n := 0; n < 1500; n++ {
				_, _ = f.WriteString(strings.Repeat(want+"\n", 50))
				if err := reader.ReadOnce(func(line string) {
					total++
					if line != want {
						foreign++
					}
				}); err != nil {
					t.Error(err)
					return
				}
			}
			if foreign > 0 || total != 1500*50 {
				t.Errorf("%c: %d of %d lines hold another file's text", want[0], foreign, total)
			}
		}()
	}
	wg.Wait()
}
