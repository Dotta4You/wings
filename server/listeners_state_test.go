package server

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pterodactyl/wings/environment"
	"github.com/pterodactyl/wings/events"
)

type busEnv struct {
	*lifecycleEnv
	bus     *events.Bus
	release chan struct{}
}

func (e *busEnv) Events() *events.Bus         { return e.bus }
func (e *busEnv) SetLogCallback(func([]byte)) {}

func (e *busEnv) WaitForStop(context.Context, time.Duration, bool) error {
	e.stopCalls.Add(1)
	<-e.release
	return nil
}

// A server that stops so fast that it is offline before the event for it stopping
// has been handled did not crash.
func TestFastStopIsNotDetectedAsCrash(t *testing.T) {
	s, env, _, _ := newLifecycleServer(t, nil, environment.ProcessRunningState)
	env.exitCode = 1
	s.Environment = &busEnv{lifecycleEnv: env, bus: events.NewBus()}
	s.OnStateChange()
	s.StartEventListeners()

	env.SetState(environment.ProcessOfflineState)
	s.Environment.Events().Publish(environment.StateChangeEvent, environment.ProcessStoppingState)
	s.Environment.Events().Publish(environment.StateChangeEvent, environment.ProcessOfflineState)

	require.Eventually(t, func() bool {
		return s.resources.State.Load() == environment.ProcessOfflineState
	}, 3*time.Second, time.Millisecond)
	select {
	case <-env.startedCh:
		t.Fatal("expected a stopped server not to be restarted")
	case <-time.After(100 * time.Millisecond):
	}
}

// Only the first caller waits for the server to stop.
func TestDiskSpaceLimiterDoesNotBlockWhileStopping(t *testing.T) {
	s, env, _, _ := newLifecycleServer(t, nil, environment.ProcessRunningState)
	release := make(chan struct{})
	s.Environment = &busEnv{lifecycleEnv: env, bus: events.NewBus(), release: release}

	dsl := newDiskLimiter(s)
	first := make(chan struct{})
	go func() {
		defer close(first)
		dsl.Trigger()
	}()
	require.Eventually(t, func() bool { return env.stopCalls.Load() == 1 }, 3*time.Second, time.Millisecond)

	second := make(chan struct{})
	go func() {
		defer close(second)
		dsl.Trigger()
	}()
	select {
	case <-second:
	case <-time.After(3 * time.Second):
		t.Error("expected Trigger to return while the server is being stopped")
	}
	close(release)
	<-first
	<-second
	assert.Equal(t, int32(1), env.stopCalls.Load())
}

// Changes to the denylist of the egg apply without restarting Wings.
func TestSyncUpdatesDenylist(t *testing.T) {
	s, _, panel, _ := newLifecycleServer(t, nil, environment.ProcessOfflineState)
	require.NoError(t, s.Filesystem().IsIgnored("server.jar"))

	settings := []byte(`{"uuid":"` + s.ID() + `","egg":{"file_denylist":["server.jar"]}}`)
	panel.mu.Lock()
	panel.cfg.Settings = settings
	panel.mu.Unlock()
	require.NoError(t, s.Sync())
	require.Error(t, s.Filesystem().IsIgnored("server.jar"))
}
