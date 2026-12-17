package grpc

import (
	"context"
	"main/aikido_types"
	"main/ipc/protos"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type batchAgent struct {
	protos.AikidoClient
	batches chan *protos.RequestBatch
}

func (a *batchAgent) OnRequestBatch(_ context.Context, batch *protos.RequestBatch, _ ...grpc.CallOption) (*protos.Empty, error) {
	a.batches <- batch
	return &protos.Empty{}, nil
}

func testBatcher(t *testing.T) (*requestBatcher, *batchAgent) {
	agent := &batchAgent{batches: make(chan *protos.RequestBatch, 3)}
	c := &configClient{agent: agent, ctx: t.Context(), env: aikido_types.EnvironmentConfigData{ServerPID: 42}}
	return newRequestBatcher(c), agent
}

func TestRequestBatchSizeAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, agent := testBatcher(t)
		req := &protos.RequestMetadataShutdown{Token: "a", Method: "GET", RouteParsed: "/pets/:number"}
		for range requestBatchSize - 1 {
			b.add(req)
		}
		synctest.Wait()
		require.Empty(t, agent.batches)

		req.RateLimited = true
		b.add(req)
		synctest.Wait()
		require.Len(t, agent.batches, 1)
		batch := <-agent.batches
		require.EqualValues(t, 42, batch.ServerPid)
		require.Len(t, batch.Routes, 1)
		require.EqualValues(t, requestBatchSize, batch.Routes[0].Hits)
		require.EqualValues(t, 1, batch.Routes[0].RateLimited)

		b.add(req)
		b.close()
		require.Len(t, agent.batches, 1)
		require.EqualValues(t, 1, (<-agent.batches).Routes[0].Hits)
	})
}

func TestRequestBatchTimerAndSchemaChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, agent := testBatcher(t)
		defer b.close()
		first := &protos.APISpec{Query: &protos.DataSchema{Type: []string{"string"}}}
		second := &protos.APISpec{Query: &protos.DataSchema{Type: []string{"number"}}}
		req := &protos.RequestMetadataShutdown{Token: "a", Method: "GET", RouteParsed: "/orders", ApiSpec: first}
		b.add(req)
		req.ApiSpec = proto.Clone(first).(*protos.APISpec)
		b.add(req)
		req.ApiSpec = second
		b.add(req)
		req.ApiSpec = first
		b.add(req)
		req.Token = "b"
		b.add(req)
		req.Method = "POST"
		b.add(req)
		req.RouteParsed = "/pets"
		b.add(req)

		synctest.Wait()
		time.Sleep(requestBatchInterval)
		synctest.Wait()
		require.Len(t, agent.batches, 1)
		routes := (<-agent.batches).Routes
		require.Len(t, routes, 6)
		require.EqualValues(t, 2, routes[0].Hits)
		require.Equal(t, "a", routes[0].Token)
		require.Same(t, second, routes[1].ApiSpec)
		require.Same(t, first, routes[2].ApiSpec)
		require.Equal(t, "b", routes[3].Token)
		require.Equal(t, "POST", routes[4].Method)
		require.Equal(t, "/pets", routes[5].RouteParsed)
		time.Sleep(requestBatchInterval)
		synctest.Wait()
		require.Empty(t, agent.batches)
	})
}

func TestRequestBatchConcurrentWriters(t *testing.T) {
	b, agent := testBatcher(t)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 10 {
				b.add(&protos.RequestMetadataShutdown{Token: "a", Method: "GET", RouteParsed: "/"})
			}
		})
	}
	wg.Wait()
	b.close()
	require.Len(t, agent.batches, 1)
	require.EqualValues(t, 100, (<-agent.batches).Routes[0].Hits)
}

type stalledBatchAgent struct {
	protos.AikidoClient
}

func (a *stalledBatchAgent) OnRequestBatch(ctx context.Context, _ *protos.RequestBatch, _ ...grpc.CallOption) (*protos.Empty, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRequestBatchStalledAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		b := newRequestBatcher(&configClient{agent: &stalledBatchAgent{}, ctx: ctx})
		start := time.Now()
		for range 5 {
			for range requestBatchSize {
				b.add(&protos.RequestMetadataShutdown{Token: "a", Method: "GET", RouteParsed: "/"})
			}
			synctest.Wait()
		}
		require.Equal(t, start, time.Now())
		require.Len(t, b.ready, cap(b.ready))
		b.close()
		require.LessOrEqual(t, time.Since(start), time.Second)
		cancel()
		<-b.done
	})
}

func TestRequestBatchLargeSchema(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, agent := testBatcher(t)
		defer b.close()
		spec := &protos.APISpec{Auth: []*protos.APIAuthType{{Name: strings.Repeat("a", requestBatchBytes)}}}
		b.add(&protos.RequestMetadataShutdown{Token: "a", Method: "GET", RouteParsed: "/", ApiSpec: spec})
		synctest.Wait()
		require.Len(t, agent.batches, 1)
	})
}
