package config

import "os"

type Config struct {
	MovieBaseURL string
	HTTPAddr     string
	GRPCAddr     string
	DatabaseURL  string
}

func Load() Config {
	return Config{
		MovieBaseURL: envOr("MOVIE_BASE_URL", "https://homeworksite.site"),
		HTTPAddr:     envOr("HTTP_ADDR", ":8080"),
		GRPCAddr:     envOr("GRPC_ADDR", ":9090"),
		DatabaseURL:  envOr("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/movies?sslmode=disable"),
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
