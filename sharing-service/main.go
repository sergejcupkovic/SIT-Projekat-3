package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sharing-service/handler"
	"sharing-service/middleware"
	"sharing-service/repository"
	"sharing-service/service"

	"stashr/proto/resilience"
	sharingpb "stashr/proto/sharing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal("JWT_SECRET environment variable is required")
	}
	neo4jPassword := os.Getenv("NEO4J_PASSWORD")
	if neo4jPassword == "" {
		log.Fatal("NEO4J_PASSWORD environment variable is required")
	}
	neo4jURI := envOr("NEO4J_URI", "neo4j://neo4j:7687")
	neo4jUser := envOr("NEO4J_USER", "neo4j")
	usersAddr := envOr("USERS_GRPC_ADDR", "users-service:50051")
	port := envOr("SHARING_GRPC_PORT", "50054")
	cfg := loadConfig()

	repo, err := repository.NewGroupRepository(neo4jURI, neo4jUser, neo4jPassword)
	if err != nil {
		log.Fatalf("Failed to create the Neo4j driver: %v", err)
	}
	defer repo.Close(context.Background())

	if err := waitForDatabase(repo); err != nil {
		log.Fatalf("Failed to connect to Neo4j: %v", err)
	}
	log.Printf("Sharing service connected to Neo4j (%s)", neo4jURI)

	usersGRPC := cfg.GRPC
	usersGRPC.RequestTimeout = cfg.UserLookupTimeout
	usersConn, err := resilience.NewClient(usersAddr, usersGRPC)
	if err != nil {
		log.Fatalf("Failed to create users-service gRPC client (%s): %v", usersAddr, err)
	}
	defer usersConn.Close()

	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("Failed to listen on :%s: %v", port, err)
	}

	srv := grpc.NewServer(append(resilience.ServerOptions(),
		grpc.ChainUnaryInterceptor(middleware.AuthUnaryInterceptor([]byte(jwtSecret))),
	)...)
	sharingpb.RegisterSharingServiceServer(srv, handler.NewGroupHandler(repo, service.NewUserDirectory(usersConn)))

	reflection.Register(srv)

	go func() {
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
		<-stop
		log.Println("Shutting down Sharing gRPC service...")
		srv.GracefulStop()
	}()

	log.Printf("Sharing gRPC service listening on :%s", port)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("gRPC server error: %v", err)
	}
}

func waitForDatabase(repo *repository.GroupRepository) error {
	const attempts = 20
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = repo.EnsureSchema(ctx)
		cancel()
		if err == nil {
			return nil
		}
		log.Printf("Waiting for Neo4j, attempt %d/%d: %v", attempt, attempts, err)
		time.Sleep(3 * time.Second)
	}
	return err
}
