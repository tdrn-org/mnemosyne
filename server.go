/*
 * Copyright (c) 2026-2027 Holger de Carne
 * SPDX-License-Identifier: Apache-2.0
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package mnemosyne

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/tdrn-org/go-httpserver"
	"github.com/tdrn-org/go-jobticker"
	"github.com/tdrn-org/mnemosyne/config"
	"github.com/tdrn-org/mnemosyne/internal/adapters/middleware/mcp"
	"github.com/tdrn-org/mnemosyne/internal/adapters/middleware/metrics"
	"github.com/tdrn-org/mnemosyne/internal/application/knowledge"
	"github.com/tdrn-org/mnemosyne/internal/application/memory"
	"github.com/tdrn-org/mnemosyne/internal/provider"
	"github.com/tdrn-org/mnemosyne/internal/provider/ollama"
	"github.com/tdrn-org/mnemosyne/internal/tokenizer"
	"github.com/tdrn-org/mnemosyne/internal/vectordb"
)

const serverJobTickerSchedule time.Duration = 5 * time.Minute

type Server struct {
	cfg             *config.Config
	httpServer      *httpserver.Instance
	baseURL         *url.URL
	vectorDB        *vectordb.Store
	embedder        provider.Embedder
	knowledge       *knowledge.Knowledge
	memory          *memory.Memory
	metricsRecorder *metrics.Recorder
	jobTicker       *jobticker.SequentialQueue
	logger          *slog.Logger
}

func StartServer(ctx context.Context, cfg *config.Config) (*Server, error) {
	// Setup early logger with configuration address (which may not be the final one).
	// We will reset the logger after listener has been created.
	earlyLogger := slog.With(slog.String("server", cfg.Server.Address))
	s := &Server{
		cfg:    cfg,
		logger: earlyLogger,
	}
	startFuncs := []func(context.Context, *config.Config) error{
		s.startProvider,
		s.startVectorDB,
		s.startHttpServer,
		s.startMetrics,
		s.startKnowledge,
		s.startMemory,
		s.startMCPHandler,
		s.startJobTicker,
	}
	for _, startFunc := range startFuncs {
		err := startFunc(ctx, cfg)
		if err != nil {
			defer s.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *Server) Run(ctx context.Context) error {
	s.logger.Info("serving HTTP requests...")
	err := s.httpServer.Serve()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	shutdownFuncs := []func(context.Context) error{
		s.shutdownJobTicker,
		s.shutdownHttpServer,
	}
	shutdownErrs := make([]error, 0, len(shutdownFuncs))
	for _, shutdownFunc := range shutdownFuncs {
		shutdownErrs = append(shutdownErrs, shutdownFunc(ctx))
	}
	return errors.Join(shutdownErrs...)
}

func (s *Server) Close() error {
	closeFuncs := []func() error{
		s.closeHttpServer,
		s.closeVectorDB,
	}
	closeErrs := make([]error, 0, len(closeFuncs))
	for _, closeFunc := range closeFuncs {
		closeErrs = append(closeErrs, closeFunc())
	}
	return errors.Join(closeErrs...)
}

func (s *Server) Ping(ctx context.Context) error {
	if s.httpServer == nil {
		return fmt.Errorf("server not started")
	}
	return nil
}

func (s *Server) startProvider(ctx context.Context, cfg *config.Config) error {
	s.logger.Info("starting Provider...", slog.String("name", string(cfg.Provider.Name)))
	switch cfg.Provider.Name {
	case config.ProviderNameDemo:
		s.embedder = provider.NewDemoProvider(&cfg.Provider.Demo)
	case config.ProviderNameOllamaCloud:
		s.embedder = ollama.NewCloudProvider(&cfg.Provider.OllamaCloud)
	case config.ProviderNameOllama:
		s.embedder = ollama.NewProvider(&cfg.Provider.Ollama)
	default:
		return fmt.Errorf("unrecognized provider name: '%s'", cfg.Provider.Name)
	}
	return nil
}

func (s *Server) startVectorDB(ctx context.Context, cfg *config.Config) error {
	vectorDB, err := vectordb.Open(&cfg.VectorDB, s.embedder.EmbeddingDimension(), cfg.VectorDB.Reset)
	if err != nil {
		return err
	}
	s.vectorDB = vectorDB
	return nil
}

func (s *Server) closeVectorDB() error {
	if s.vectorDB == nil {
		return nil
	}
	return s.vectorDB.Close()
}

func (s *Server) startHttpServer(ctx context.Context, cfg *config.Config) error {
	s.logger.Info("starting HTTP server...", slog.String("address", cfg.Server.Address))
	httpServerOptions := httpServerOptions(&cfg.Server)
	httpServer, err := httpserver.Listen(ctx, "tcp", cfg.Server.Address, httpServerOptions...)
	if err != nil {
		return err
	}
	s.httpServer = httpServer
	if cfg.Server.PublicURL.URL != nil {
		s.baseURL = cfg.Server.PublicURL.URL
	} else {
		s.baseURL = httpServer.BaseURL()
	}
	// Replace early logger by one attributed with actual URL
	s.logger = slog.With(slog.String("baseURL", s.baseURL.String()))
	return nil
}

func (s *Server) shutdownHttpServer(ctx context.Context) error {
	if s.httpServer == nil {
		return nil
	}
	s.logger.Info("shutting down HTTP server...")
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) closeHttpServer() error {
	if s.httpServer == nil {
		return nil
	}
	s.logger.Info("closing HTTP server...")
	return s.httpServer.Close()
}

func (s *Server) startMetrics(ctx context.Context, cfg *config.Config) error {
	if cfg.Metrics.Enabled {
		s.logger.Info("enabling metrics endpoint...", slog.String("path", cfg.Metrics.Path))
		registry := prometheus.NewRegistry()
		s.metricsRecorder = metrics.NewRecorder(registry)
		s.httpServer.Handle("GET "+cfg.Metrics.Path, promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	} else {
		s.metricsRecorder = metrics.NewRecorder(nil)
	}
	return nil
}

func (s *Server) startKnowledge(ctx context.Context, cfg *config.Config) error {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	s.knowledge = knowledge.NewKnowledge(ctx, &cfg.Knowledge, s.vectorDB, tokenizer, s.embedder, s.metricsRecorder)
	return nil
}

func (s *Server) startMemory(_ context.Context, cfg *config.Config) error {
	s.memory = memory.NewMemory(&cfg.Memory, s.vectorDB, s.embedder, s.metricsRecorder)
	return nil
}

func (s *Server) startMCPHandler(_ context.Context, _ *config.Config) error {
	s.httpServer.Handle("/mcp", mcp.NewHandler(s.runtime()))
	return nil
}

func (s *Server) startJobTicker(ctx context.Context, cfg *config.Config) error {
	schedule := serverJobTickerSchedule
	deadline := 60 * time.Minute
	jobs := []jobticker.JobFunc{
		s.knowledge.Sync,
		s.memory.Sync,
	}
	s.jobTicker = jobticker.StartSequential(ctx, schedule, deadline, jobs...)
	return nil
}

func (s *Server) shutdownJobTicker(ctx context.Context) error {
	if s.jobTicker == nil {
		return nil
	}
	return s.jobTicker.Shutdown(ctx)
}
