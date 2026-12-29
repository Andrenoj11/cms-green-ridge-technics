// Package revalidate tells the Next.js landing page that published content changed.
// Calls are debounced so publishing several entries triggers one refresh.
package revalidate

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Status struct {
	Configured bool    `json:"configured"`
	LastOK     *string `json:"lastOk"`
	LastError  string  `json:"lastError"`
	LastTried  *string `json:"lastTried"`
}

type Notifier struct {
	site        string // for the log
	url, secret string
	client      *http.Client
	trigger     chan struct{}
	mu          sync.Mutex
	status      Status
}

func New(site, url, secret string) *Notifier {
	return &Notifier{
		site: site,
		url:  url, secret: secret,
		client:  &http.Client{Timeout: 15 * time.Second},
		trigger: make(chan struct{}, 1),
		status:  Status{Configured: url != ""},
	}
}

// Notify schedules a revalidation; it never blocks.
func (n *Notifier) Notify() {
	if n.url == "" {
		return
	}
	select {
	case n.trigger <- struct{}{}:
	default:
	}
}

func (n *Notifier) Status() Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.status
}

// Run processes notifications until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	if n.url == "" {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.trigger:
		}
		// Debounce: collect further publishes for a moment.
		select {
		case <-ctx.Done():
			return
		case <-time.After(1500 * time.Millisecond):
		}
		select {
		case <-n.trigger:
		default:
		}
		n.send(ctx)
	}
}

func (n *Notifier) send(ctx context.Context) {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			}
		}
		if err = n.post(ctx); err == nil {
			break
		}
	}
	t := time.Now().UTC().Format(time.RFC3339)
	n.mu.Lock()
	n.status.LastTried = &t
	if err == nil {
		n.status.LastOK, n.status.LastError = &t, ""
	} else {
		n.status.LastError = err.Error()
	}
	n.mu.Unlock()
	if err != nil {
		slog.Error("revalidate landing page", "site", n.site, "err", err)
	} else {
		slog.Info("landing page revalidated", "site", n.site)
	}
}

// SendNow revalidates immediately (used by the CLI).
func (n *Notifier) SendNow(ctx context.Context) error {
	if n.url == "" {
		return nil
	}
	return n.post(ctx)
}

func (n *Notifier) post(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, strings.NewReader(`{"tag":"cms"}`))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+n.secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("landing page responded %s", resp.Status)
	}
	return nil
}
