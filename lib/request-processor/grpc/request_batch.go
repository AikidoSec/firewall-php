package grpc

import (
	"context"
	"main/ipc/protos"
	"main/log"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
)

const (
	requestBatchSize     = 100
	requestBatchInterval = time.Second
	requestBatchBytes    = 1 << 20
)

type routeKey struct {
	token, method, route string
}

type requestBatcher struct {
	mu           sync.Mutex
	lastByRoute  map[routeKey]*protos.RouteStats
	pending      []*protos.RouteStats
	count, bytes int
	ready        chan []*protos.RouteStats
	done         chan struct{}
	closed       bool
}

func newRequestBatcher(c *configClient) *requestBatcher {
	b := &requestBatcher{
		lastByRoute: make(map[routeKey]*protos.RouteStats),
		ready:       make(chan []*protos.RouteStats, 2),
		done:        make(chan struct{}),
	}
	go b.sendBatches(c)
	return b
}

func RecordRoute(req *protos.RequestMetadataShutdown) {
	if c := activeConfig.Load(); c != nil {
		c.requests.add(req)
	}
}

func (b *requestBatcher) add(req *protos.RequestMetadataShutdown) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}

	key := routeKey{req.Token, req.Method, req.RouteParsed}
	stats := b.lastByRoute[key]
	// Schema merging is order-sensitive. Keep a new observation when the schema changes.
	if stats == nil || !proto.Equal(stats.ApiSpec, req.ApiSpec) {
		stats = &protos.RouteStats{Token: req.Token, Method: req.Method, RouteParsed: req.RouteParsed, ApiSpec: req.ApiSpec}
		b.pending = append(b.pending, stats)
		b.lastByRoute[key] = stats
		b.bytes += proto.Size(stats)
	}
	stats.Hits++
	if req.RateLimited {
		stats.RateLimited++
	}
	b.count++
	if b.count >= requestBatchSize || b.bytes >= requestBatchBytes {
		b.flushLocked()
	}
}

func (b *requestBatcher) flushLocked() {
	if len(b.pending) == 0 {
		return
	}
	select {
	case b.ready <- b.pending:
	default:
		// A stalled agent must not block PHP or grow the worker's memory without bound.
		log.Warnf(nil, "Request reporting queue full, dropping %d requests", b.count)
	}
	clear(b.lastByRoute)
	b.pending = nil
	b.count, b.bytes = 0, 0
}

func (b *requestBatcher) sendBatches(c *configClient) {
	defer close(b.done)
	ticker := time.NewTicker(requestBatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			b.mu.Lock()
			b.flushLocked()
			b.mu.Unlock()
		case routes, ok := <-b.ready:
			if !ok {
				return
			}
			batch := &protos.RequestBatch{ServerPid: c.env.ServerPID, Routes: routes}
			ctx, cancel := context.WithTimeout(c.ctx, time.Second)
			_, err := c.agent.OnRequestBatch(ctx, batch)
			cancel()
			if err != nil {
				log.Warnf(nil, "Could not send request batch: %v", err)
			}
		}
	}
}

func (b *requestBatcher) close() {
	b.mu.Lock()
	b.closed = true
	b.flushLocked()
	close(b.ready)
	b.mu.Unlock()
	select {
	case <-b.done:
	case <-time.After(time.Second):
	}
}
