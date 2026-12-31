package downloader

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pterodactyl/wings/server"
)

// Requests sent at the same time cannot exceed the download limit.
func TestTryNewEnforcesLimit(t *testing.T) {
	s, err := server.New(nil)
	require.NoError(t, err)
	s.Config().Uuid = "limit-test"

	var created atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if TryNew(s, DownloadRequest{}, 3) != nil {
				created.Add(1)
			}
		})
	}
	wg.Wait()
	require.Equal(t, int32(3), created.Load())

	active := ByServer(s.ID())
	require.Len(t, active, 3)
	for _, dl := range active {
		instance.remove(dl.Identifier)
	}
	dl := TryNew(s, DownloadRequest{}, 3)
	require.NotNil(t, dl)
	instance.remove(dl.Identifier)
}
