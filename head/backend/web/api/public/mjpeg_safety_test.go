package public

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestMJPEGDownloadProgressSnapshotNoRace(t *testing.T) {
	fontMutex.Lock()
	origReady := fontReady
	origErr := fontError
	fontReady = false
	fontError = nil
	fontMutex.Unlock()

	downloadMutex.Lock()
	origDownloading := downloading
	origProgress := downloadProgress
	downloading = true
	downloadProgress = &DownloadProgress{
		Total:      10 << 20,
		Downloaded: 1 << 20,
		Speed:      512 << 10,
		StartTime:  time.Now().UTC(),
	}
	downloadMutex.Unlock()

	t.Cleanup(func() {
		fontMutex.Lock()
		fontReady = origReady
		fontError = origErr
		fontMutex.Unlock()
		downloadMutex.Lock()
		downloading = origDownloading
		downloadProgress = origProgress
		downloadMutex.Unlock()
	})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			downloadMutex.Lock()
			if downloadProgress != nil {
				downloadProgress.Downloaded += 1024
				downloadProgress.Speed = float64(1024 * (i + 1))
			}
			downloadMutex.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			img := renderFrame(context.Background(), "en", nil)
			if img == nil {
				t.Error("expected rendered progress frame")
				return
			}
		}
	}()
	wg.Wait()
}
