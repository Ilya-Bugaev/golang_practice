package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"movieservice/internal/adapter"
	"movieservice/internal/config"
	grpchandler "movieservice/internal/handler/grpc"
	httphandler "movieservice/internal/handler/http"
	"movieservice/internal/repository/postgres"
	"movieservice/internal/usecase"
	"movieservice/proto"
)

func main() {
	cfg := config.Load()

	ctx := context.Background()
	repo, err := postgres.NewMovieRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("postgres: %v", err)
	}
	defer repo.Close()

	if err := postgres.Migrate(ctx, repo.Pool()); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	client := adapter.NewMovieClient(cfg.MovieBaseURL)
	svc := usecase.NewMovieService(client, repo)

	log.Printf("syncing movies from %s", cfg.MovieBaseURL)
	if err := svc.Sync(ctx); err != nil {
		log.Printf("sync movies: %v", err)
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httphandler.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		log.Printf("HTTP on %s → http://localhost%s/swagger/index.html", cfg.HTTPAddr, cfg.HTTPAddr)
		log.Fatal(httpServer.ListenAndServe())
	}()

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("grpc listen: %v", err)
	}
	gs := grpc.NewServer()
	proto.RegisterMovieServiceServer(gs, grpchandler.New(svc))
	reflection.Register(gs)
	log.Printf("gRPC on %s", cfg.GRPCAddr)
	log.Fatal(gs.Serve(lis))
}
