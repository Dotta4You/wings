package transfer

import (
	"context"
	"testing"
)

// An incoming transfer that fails before its server has been created is canceled
// without a server.
func TestCancelWithoutServer(t *testing.T) {
	New(context.Background(), nil).Cancel()
}
