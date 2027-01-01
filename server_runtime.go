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
	"log/slog"
	"net/url"

	"github.com/tdrn-org/mnemosyne/internal/domain"
)

func (s *Server) runtime() *serverRuntime {
	return &serverRuntime{server: s}
}

type serverRuntime struct {
	server *Server
}

func (runtime *serverRuntime) BaseURL() *url.URL {
	return runtime.server.baseURL
}

func (runtime *serverRuntime) Knowledge() domain.Knowledge {
	return runtime.server.knowledge
}

func (runtime *serverRuntime) Memory() domain.MemoryStore {
	return runtime.server.memory
}

func (runtime *serverRuntime) Logger() *slog.Logger {
	return runtime.server.logger
}

func (runtime *serverRuntime) Ping(ctx context.Context) error {
	return nil
}
