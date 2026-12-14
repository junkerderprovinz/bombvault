package vault

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// WaitReady returns once the service answers on its health path, or an error
// when it does not within timeout.
func WaitReady(ctx context.Context, timeout time.Duration) error {
	return waitReady(ctx, Address(), timeout, 250*time.Millisecond)
}

func waitReady(ctx context.Context, address string, timeout, every time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		if answers(ctx, address) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the protected folder did not answer within %s", timeout)
		case <-time.After(every):
		}
	}
}

func answers(ctx context.Context, address string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}
