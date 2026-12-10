package grpc

import (
	"context"
	"encoding/json"
	"main/globals"
	"main/ipc/protos"
	"main/sidequest"
)

func GetSidequestResponse(ctx context.Context, lookup *protos.SidequestRequest, readFields func([]*string) []byte) *sidequest.Action {
	if client == nil {
		return nil
	}
	stream, err := client.ServeSidequest(ctx)
	if err != nil {
		return nil
	}
	defer stream.CloseSend()
	lookup.ServerPid = globals.EnvironmentConfig.ServerPID
	if stream.Send(lookup) != nil {
		return nil
	}
	action := receiveSidequestAction(stream)
	if action != nil && action.Kind == "form" && action.ContinuationId != "" && action.BodyFields != nil && ctx.Err() == nil {
		fields := readFields(action.BodyFields)
		if fields == nil || ctx.Err() != nil {
			return nil
		}
		if stream.Send(&protos.SidequestRequest{ContinuationId: action.ContinuationId, BodyFieldsJson: fields}) != nil {
			return nil
		}
		action = receiveSidequestAction(stream)
	}
	if action == nil || action.Kind != "decoy" || ctx.Err() != nil {
		return nil
	}
	return action
}

func receiveSidequestAction(stream protos.Aikido_ServeSidequestClient) *sidequest.Action {
	reply, err := stream.Recv()
	var action sidequest.Action
	if err != nil || json.Unmarshal(reply.ActionJson, &action) != nil {
		return nil
	}
	return &action
}
