package grpc

import (
	"encoding/json"
	. "main/aikido_types"
	"main/cloud"
	"main/globals"
	"main/ipc/protos"
	"net/netip"
	"sync/atomic"
)

var sidequestInflight atomic.Int64

func (s *GrpcServer) ServeSidequest(stream protos.Aikido_ServeSidequestServer) error {
	lookup, err := stream.Recv()
	if err != nil {
		return err
	}
	server := globals.GetServer(ServerKey{Token: lookup.Token, ServerPID: lookup.ServerPid})
	if server == nil {
		return nil
	}
	addr, err := netip.ParseAddr(lookup.IpAddress)
	if err != nil {
		return nil
	}
	policy := server.CloudPolicy
	policy.ConfigCacheMutex.Lock()
	settings := policy.Sidequest
	eligible := settings.Enabled != nil && *settings.Enabled && settings.IPs[addr.Unmap()]
	policy.ConfigCacheMutex.Unlock()
	if !eligible {
		return nil
	}
	for {
		n := sidequestInflight.Load()
		if n >= int64(settings.MaxInflightRequests) {
			return nil
		}
		if sidequestInflight.CompareAndSwap(n, n+1) {
			break
		}
	}
	defer sidequestInflight.Add(-1)

	payload := map[string]string{"ipAddress": lookup.IpAddress, "method": lookup.Method, "path": lookup.Path}
	if lookup.UserId != "" {
		payload["userId"] = lookup.UserId
	}
	reply, err := cloud.PostSidequest(stream.Context(), server, "response", payload)
	if err != nil || len(reply) == 0 {
		return err
	}
	if err := stream.Send(&protos.SidequestReply{ActionJson: reply}); err != nil {
		return err
	}
	form, err := stream.Recv()
	if err != nil || form.ContinuationId == "" || stream.Context().Err() != nil {
		return nil
	}
	submission := map[string]any{"ipAddress": lookup.IpAddress, "continuationId": form.ContinuationId, "bodyFields": json.RawMessage(form.BodyFieldsJson)}
	reply, err = cloud.PostSidequest(stream.Context(), server, "submit", submission)
	if err != nil || len(reply) == 0 {
		return err
	}
	return stream.Send(&protos.SidequestReply{ActionJson: reply})
}
