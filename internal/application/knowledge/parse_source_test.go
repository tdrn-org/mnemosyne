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

package knowledge

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/config"
	"github.com/tdrn-org/mnemosyne/internal/parser/markdown"
	"github.com/tdrn-org/mnemosyne/internal/tokenizer"
)

// TestParseSourceKeepsStoreAndPathApart pins down that a chunk carries the store
// name in Store and the file's relative path in Path. Both are plain strings, so
// passing them to the parser the wrong way round compiles without a warning and
// silently breaks every store-scoped search - the filter then compares the store
// name against a file path. That regression was live; this test needs no Qdrant
// and runs wherever a Qdrant-less unit test runs.
func TestParseSourceKeepsStoreAndPathApart(t *testing.T) {
	s := &markdownSync{
		Cfg: &config.MarkdownSourceConfig{
			Store:  "test-store",
			Nature: config.MarkdownNature(markdown.NatureSilverBullet),
		},
		Parser: markdown.NewParser(markdown.NatureSilverBullet, &tokenizer.EstimateTokenizer{RunesPerToken: 4}),
	}
	chunks, err := s.parseSource(time.Now(), "20_Projects/Beispiel.md", []byte("# Titel\n\nEin Absatz Text.\n"))
	require.NoError(t, err)
	require.NotEmpty(t, chunks)
	for _, chunk := range chunks {
		require.Equal(t, "test-store", chunk.Store)
		require.Equal(t, "20_Projects/Beispiel.md", chunk.Path)
	}
}
