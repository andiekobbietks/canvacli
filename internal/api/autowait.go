package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"time"
)

// MaxAutoWait caps how long AutoWaitTransport sleeps before its one retry.
const MaxAutoWait = 60 * time.Second

// AutoWaitTransport implements --auto-wait: on a 429 it sleeps for the
// Retry-After value (1s when absent, capped at MaxAutoWait) and retries the
// request once. A second 429 is returned as is and becomes rate_limited.
type AutoWaitTransport struct {
	Base http.RoundTripper
	// Sleep waits for d or until ctx is done; nil uses a real timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

func (t *AutoWaitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil && req.GetBody == nil {
		body, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body)), nil
		}
	}
	resp, err := t.Base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusTooManyRequests {
		return resp, err
	}
	wait := retryAfter(resp.Header.Get("Retry-After"))
	sleep := t.Sleep
	if sleep == nil {
		sleep = sleepCtx
	}
	if err := sleep(req.Context(), wait); err != nil {
		return resp, nil // context ended: surface the original 429
	}
	resp.Body.Close()
	retry := req.Clone(req.Context())
	if req.GetBody != nil {
		b, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		retry.Body = b
	}
	return t.Base.RoundTrip(retry)
}

func retryAfter(v string) time.Duration {
	d := time.Second
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		d = time.Duration(secs) * time.Second
	}
	if d > MaxAutoWait {
		d = MaxAutoWait
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
