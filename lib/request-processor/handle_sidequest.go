package main

// #include "../API.h"
import "C"
import (
	stdcontext "context"
	"main/context"
	"main/grpc"
	"main/instance"
	"main/ipc/protos"
	"main/sidequest"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

func OnAutoBlockRequest(inst *instance.RequestProcessorInstance) string {
	if request := context.GetContext(inst); request == nil || request.CheckedAtWorkerInit {
		return ""
	}
	return autoBlockOrServeSidequest(inst, false)
}

func OnWorkerSidequest(inst *instance.RequestProcessorInstance) string {
	return autoBlockOrServeSidequest(inst, true)
}

func autoBlockOrServeSidequest(inst *instance.RequestProcessorInstance, workerInit bool) string {
	server := inst.GetCurrentServer()
	if server == nil {
		return ""
	}
	server.CloudConfigMutex.Lock()
	settings := server.Sidequest
	server.CloudConfigMutex.Unlock()
	var ip netip.Addr
	if settings.GetEnabled() {
		ip, _ = netip.ParseAddr(context.GetIp(inst))
	}
	eligible := ip.IsValid() && settings.Ips[ip.Unmap().String()]
	if workerInit && !eligible {
		return ""
	}
	request := context.GetContext(inst)
	request.CheckedAtWorkerInit = workerInit
	if block := OnGetAutoBlockingStatus(inst); block != "" || !eligible {
		return block
	}
	if context.IsIpBypassed(inst) || context.IsEndpointProtectionTurnedOff(inst) {
		return ""
	}
	method := request.Callback(inst, C.CONTEXT_SIDEQUEST_METHOD)
	path, _, _ := strings.Cut(context.GetRoute(inst), "#")
	if method == "" || !strings.HasPrefix(path, "/") {
		return ""
	}
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), time.Duration(settings.ResponseTimeoutMs)*time.Millisecond)
	defer cancel()
	lookup := &protos.SidequestRequest{
		Token: inst.GetCurrentToken(), IpAddress: ip.Unmap().String(), UserId: context.GetUserId(inst),
		Method: method, Path: path,
	}
	action := grpc.GetSidequestResponse(ctx, lookup, func(names []*string) []byte {
		return readSidequestForm(inst, names, settings.MaxBodySizeBytes)
	})
	if action == nil {
		return ""
	}
	decoy := action.Decoy(method)
	if decoy == "" || ctx.Err() != nil {
		return ""
	}
	return decoy
}

func readSidequestForm(inst *instance.RequestProcessorInstance, names []*string, maxBytes int64) []byte {
	headers := context.GetHeadersParsed(inst)
	if _, encoded := headers["content_encoding"]; encoded {
		return nil
	}
	rawLength, _ := headers["content_length"].(string)
	length, err := strconv.ParseUint(rawLength, 10, 31)
	if err != nil || int64(length) > maxBytes {
		return nil
	}
	rawType, _ := headers["content_type"].(string)
	mediaType, _, _ := strings.Cut(rawType, ";")
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType != "application/json" && mediaType != "application/x-www-form-urlencoded" {
		return nil
	}
	body := context.GetContext(inst).Callback(inst, C.CONTEXT_SIDEQUEST_BODY)
	if uint64(len(body)) != length {
		return nil
	}
	return sidequest.FormFields(mediaType, body, names)
}
