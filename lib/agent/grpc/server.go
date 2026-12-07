package grpc

import (
	"context"
	"fmt"
	"main/cloud"
	"main/constants"
	"main/globals"
	"main/ipc/protos"
	"main/log"
	"main/server_utils"
	"main/utils"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"

	. "main/aikido_types"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GrpcServer struct {
	protos.AikidoServer
}

func (s *GrpcServer) OnConfig(ctx context.Context, req *protos.Config) (*protos.Empty, error) {
	token := req.GetToken()
	if token == "" {
		return &protos.Empty{}, nil
	}

	server := globals.GetServer(ServerKey{Token: token, ServerPID: req.GetServerPid()})
	if server != nil {
		log.Debugf(server.Logger, "Server \"AIK_RUNTIME_***%s\" already exists, skipping config update (request processor PID: %d, server PID: %d)", utils.AnonymizeToken(token), req.GetRequestProcessorPid(), req.GetServerPid())
		return &protos.Empty{}, nil
	}

	server_utils.Register(ServerKey{Token: token, ServerPID: req.GetServerPid()}, req.GetRequestProcessorPid(), req)
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnPackages(ctx context.Context, req *protos.Packages) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	storePackages(server, req.GetPackages())
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnAIUsage(ctx context.Context, req *protos.AIUsage) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server != nil {
		server.StoreAIUsage(req)
	}
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnDomain(ctx context.Context, req *protos.Domain) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received domain: %s:%d", req.GetDomain(), req.GetPort())
	storeDomain(server, req.GetDomain(), req.GetPort())
	return &protos.Empty{}, nil
}

func (s *GrpcServer) GetRateLimitingStatus(ctx context.Context, req *protos.RateLimitingInfo) (*protos.RateLimitingStatus, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.RateLimitingStatus{Block: false}, nil
	}
	log.Debugf(server.Logger, "Received rate limiting info: %s %s %s %s %s %s", req.GetMethod(), req.GetRoute(), req.GetRouteParsed(), req.GetUser(), req.GetIp(), req.GetRateLimitGroup())
	return getRateLimitingStatus(server, req.GetMethod(), req.GetRoute(), req.GetRouteParsed(), req.GetUser(), req.GetIp(), req.GetRateLimitGroup()), nil
}

func (s *GrpcServer) OnRequestShutdown(ctx context.Context, req *protos.RequestMetadataShutdown) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received request metadata: %s %s %d %s %s %v", req.GetMethod(), req.GetRouteParsed(), req.GetStatusCode(), req.GetUser(), req.GetIp(), req.GetApiSpec())
	if req.GetShouldDiscoverRoute() || req.GetRateLimited() {
		go storeTotalStats(server, req.GetRouteParsed(), req.GetRateLimited())
		go storeRoute(server, req.GetMethod(), req.GetRouteParsed(), req.GetApiSpec(), req.GetRateLimited())
	}
	go updateAttackWaveCountsAndDetect(server, req.GetIsWebScanner(), req.GetIp(), req.GetUser(), req.GetUserAgent(), req.GetMethod(), req.GetUrl())

	return &protos.Empty{}, nil
}

func (s *GrpcServer) SubscribeCloudConfig(req *protos.Config, stream grpc.ServerStreamingServer[protos.CloudConfig]) error {
	if req.GetToken() == "" {
		return status.Error(codes.InvalidArgument, "missing site token")
	}
	key := ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()}
	server := server_utils.RegisterSubscriber(key, req)
	storePackages(server, req.GetPackages())
	atomic.StoreInt64(&server.LastConnectionTime, utils.GetTime())

	for {
		snapshot, changed := subscribedConfig(server)
		if snapshot != nil {
			if err := stream.Send(snapshot); err != nil {
				return err
			}
		}
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-server.PollingData.ConfigPollingRoutineChannel:
			return status.Error(codes.NotFound, "site unregistered")
		case <-changed:
		}
	}
}

func (s *GrpcServer) GetCloudConfig(ctx context.Context, req *protos.CloudConfigUpdatedAt) (*protos.CloudConfig, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		log.Warnf(log.MainLogger, "Server \"AIK_RUNTIME_***%s\" not found, returning nil", utils.AnonymizeToken(req.GetToken()))
		return nil, status.Error(codes.NotFound, "Server not found")
	}

	atomic.StoreInt64(&server.LastConnectionTime, utils.GetTime())
	cloudConfig := getCloudConfig(server, req.GetConfigUpdatedAt())
	if cloudConfig == nil {
		return &protos.CloudConfig{}, nil
	}
	log.Debugf(server.Logger, "Returning cloud config update for server \"AIK_RUNTIME_***%s\"!", utils.AnonymizeToken(req.GetToken()))
	return cloudConfig, nil
}

func (s *GrpcServer) OnUser(ctx context.Context, req *protos.User) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received user event: %s", req.GetId())
	go onUserEvent(server, req.GetId(), req.GetUsername(), req.GetIp())
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnCustomEvent(ctx context.Context, req *protos.CustomEvent) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}

	cloud.ScheduleCustomEvent(server, req)
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnAttackDetected(ctx context.Context, req *protos.AttackDetected) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	cloud.ScheduleAttackDetectedEvent(server, req, "detected_attack")
	storeAttackStats(server, req)
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnMonitoredSinkStats(ctx context.Context, req *protos.MonitoredSinkStats) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	storeSinkStats(server, req)
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnMiddlewareInstalled(ctx context.Context, req *protos.MiddlewareInstalledInfo) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received MiddlewareInstalled")
	atomic.StoreUint32(&server.MiddlewareInstalled, 1)
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnMonitoredIpMatch(ctx context.Context, req *protos.MonitoredIpMatch) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received MonitoredIpMatch: %v", req.GetLists())

	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	storeMonitoredListsMatches(&server.StatsData.IpAddressesMatches, req.GetLists())
	return &protos.Empty{}, nil
}

func (s *GrpcServer) OnMonitoredUserAgentMatch(ctx context.Context, req *protos.MonitoredUserAgentMatch) (*protos.Empty, error) {
	server := globals.GetServer(ServerKey{Token: req.GetToken(), ServerPID: req.GetServerPid()})
	if server == nil {
		return &protos.Empty{}, nil
	}
	log.Debugf(server.Logger, "Received MonitoredUserAgentMatch: %v", req.GetLists())

	server.StatsData.StatsMutex.Lock()
	defer server.StatsData.StatsMutex.Unlock()

	storeMonitoredListsMatches(&server.StatsData.UserAgentsMatches, req.GetLists())
	return &protos.Empty{}, nil
}

const maxMessageSize = 100 * 1024 * 1024

var grpcServer *grpc.Server

func newServer() *grpc.Server {
	server := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxMessageSize),
		grpc.MaxSendMsgSize(maxMessageSize),
	)
	protos.RegisterAikidoServer(server, &GrpcServer{})
	return server
}

func StartServer(lis net.Listener) {
	grpcServer = newServer()

	log.Infof(log.MainLogger, "gRPC server is running on Unix socket %s", constants.SocketPath)
	if err := grpcServer.Serve(lis); err != nil {
		log.Warnf(log.MainLogger, "gRPC server failed to serve: %v", err)
	}
	log.Info(log.MainLogger, "gRPC server went down!")
	lis.Close()
}

// Creates the /run/aikido-* folder if it does not exist, in order for the socket creation to succeed
// For now, this folder has 777 permissions as we don't know under which user the php requests will run under (apache, nginx, www-data, forge, ...)
func createRunDirFolderIfNotExists() {
	runDirectory := filepath.Dir(constants.SocketPath)
	if _, err := os.Stat(runDirectory); os.IsNotExist(err) {
		err := os.MkdirAll(runDirectory, 0777)
		if err != nil {
			log.Errorf(log.MainLogger, "Error in creating run directory: %v\n", err)
		} else {
			log.Infof(log.MainLogger, "Run directory %s created successfully.\n", runDirectory)
		}
	} else {
		log.Infof(log.MainLogger, "Run directory %s already exists.\n", runDirectory)
	}
}

func Init() bool {
	// Remove the socket file if it already exists
	if _, err := os.Stat(constants.SocketPath); err == nil {
		os.RemoveAll(constants.SocketPath)
	}

	createRunDirFolderIfNotExists()

	lis, err := net.Listen("unix", constants.SocketPath)
	if err != nil {
		panic(fmt.Sprintf("failed to listen: %v", err))
	}

	// Change the permissions of the socket to make it accessible by non-root users
	// For now, this socket has 777 permissions as we don't know under which user the php requests will run under (apache, nginx, www-data, forge, ...)
	if err := os.Chmod(constants.SocketPath, 0777); err != nil {
		panic(fmt.Sprintf("failed to change permissions of Unix socket: %v", err))
	}

	go StartServer(lis)
	return true
}

func Uninit() {
	if grpcServer != nil {
		grpcServer.Stop()
		log.Infof(log.MainLogger, "gRPC server has been stopped!")
	}

	// Remove the socket file if it exists
	if _, err := os.Stat(constants.SocketPath); err == nil {
		if err := os.RemoveAll(constants.SocketPath); err != nil {
			panic(fmt.Sprintf("failed to remove existing socket: %v", err))
		}
	}
}
