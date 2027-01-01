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

package vectordb_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/config"
	"github.com/tdrn-org/mnemosyne/internal/provider"
	"github.com/tdrn-org/mnemosyne/internal/vectordb"
)

func testVectorDB(t *testing.T) (*vectordb.Store, provider.Embedder) {
	embedder := testProvider(t)
	_ = embedder // used below, but test may skip before reaching
	store, err := vectordb.Open(testConfig(t), embedder.EmbeddingDimension(), true)
	require.NoError(t, err)
	return store, embedder
}

func testConfig(t *testing.T) *config.VectorDBConfig {
	address := os.Getenv("VECTORDB_ADDRESS")
	tenant := os.Getenv("VECTORDB_TENANT")
	if address == "" || tenant == "" {
		t.Skip("VectorDB address/tenant not set; skipping tests")
	}
	return &config.VectorDBConfig{
		Address:                address,
		TLS:                    !strings.HasPrefix(address, "localhost"),
		SkipCompatibilityCheck: true,
		Tenant:                 tenant,
	}
}

func testProvider(_ *testing.T) provider.Embedder {
	return provider.NewDemoProvider(&config.DemoProviderConfig{EmbeddingDimension: 256})
}
