/*
 * Copyright 2026 Holger de Carne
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

package markdown_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/internal/parser/markdown"
	"github.com/tdrn-org/mnemosyne/internal/tokenizer"
)

const genericMDFile string = "testdata/generic.md"

func TestParser(t *testing.T) {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(t.Name(), tokenizer)
	source, err := os.ReadFile(genericMDFile)
	require.NoError(t, err)
	chunks, err := parser.Parse(time.Now(), genericMDFile, source, 10)
	require.NoError(t, err)
	// A token limit of 10 splits the document at every heading: the root section
	// plus each heading section that carries text of its own. Sections holding
	// only child sections produce no chunk.
	require.Len(t, chunks, 10)
	for _, chunk := range chunks {
		require.NotEmpty(t, chunk.Content)
	}
}

func TestParserChunksBySection(t *testing.T) {
	// Regression: the parent token count used to stay at zero, so with a
	// realistic token limit every document became exactly one chunk. That
	// silently truncated the embedded text at the embedder's context limit and
	// made the whole document compete as a single vector.
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(t.Name(), tokenizer)
	source, err := os.ReadFile(genericMDFile)
	require.NoError(t, err)
	chunks, err := parser.Parse(time.Now(), genericMDFile, source, 512)
	require.NoError(t, err)
	require.Greater(t, len(chunks), 1)
	for _, chunk := range chunks {
		require.NotEmpty(t, chunk.Content)
	}
}
