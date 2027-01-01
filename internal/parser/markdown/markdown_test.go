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

package markdown_test

import (
	_ "embed"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/internal/parser/markdown"
	"github.com/tdrn-org/mnemosyne/internal/tokenizer"
)

const genericMDFile string = "testdata/generic.md"

//go:embed testdata/generic.md
var genericMDSource []byte

func TestParserGeneric(t *testing.T) {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(markdown.NatureGeneric, tokenizer)
	chunks, err := parser.Parse(time.Now(), t.Name(), genericMDFile, genericMDSource, 10)
	require.NoError(t, err)
	// A token limit of 10 splits the document at every heading: the root section
	// plus each heading section that carries text of its own. Sections holding
	// only child sections produce no chunk.
	require.Len(t, chunks, 10)
	for _, chunk := range chunks {
		require.NotEmpty(t, chunk.Content)
	}
}

const obsidianMDFile string = "testdata/obsidian.md"

//go:embed testdata/obsidian.md
var obsidianMDSource []byte

func TestParserObsidian(t *testing.T) {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(markdown.NatureObsidian, tokenizer)
	chunks, err := parser.Parse(time.Now(), t.Name(), obsidianMDFile, obsidianMDSource, 10)
	require.NoError(t, err)
	require.Len(t, chunks, 5)
	for _, chunk := range chunks {
		require.NotEmpty(t, chunk.Content)
	}
}

const silverbulletMDFile string = "testdata/silverbullet.md"

//go:embed testdata/silverbullet.md
var silverbulletMDSource []byte

func TestParserSilverBullet(t *testing.T) {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(markdown.NatureSilverBullet, tokenizer)
	chunks, err := parser.Parse(time.Now(), t.Name(), silverbulletMDFile, silverbulletMDSource, 10)
	require.NoError(t, err)
	require.Len(t, chunks, 5)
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
	parser := markdown.NewParser(markdown.NatureGeneric, tokenizer)
	chunks, err := parser.Parse(time.Now(), t.Name(), genericMDFile, genericMDSource, 512)
	require.NoError(t, err)
	require.Greater(t, len(chunks), 1)
	for _, chunk := range chunks {
		require.NotEmpty(t, chunk.Content)
	}
}

const uniqueChunkIDsMDFile string = "testdata/uniqueChunkIDs.md"

//go:embed testdata/uniqueChunkIDs.md
var uniqueChunkIDsMDSource []byte

// TestParserChunkIDsAreUnique pins down that a document never yields two chunks with
// the same id. The id path used to be concatenated without a separator, so a section
// with a heading path and an empty title hashed to the same id as a section with an
// empty heading path and that title. A heading level jump produces exactly such an
// intermediate section, and the store then silently kept only one of the two chunks.
func TestParserChunkIDsAreUnique(t *testing.T) {
	tokenizer := &tokenizer.EstimateTokenizer{RunesPerToken: 4}
	parser := markdown.NewParser(markdown.NatureGeneric, tokenizer)
	chunks, err := parser.Parse(time.Now(), t.Name(), uniqueChunkIDsMDFile, uniqueChunkIDsMDSource, 5)
	require.NoError(t, err)
	require.Greater(t, len(chunks), 3)
	ids := make(map[string]struct{}, len(chunks))
	for _, chunk := range chunks {
		_, duplicate := ids[chunk.ID]
		require.Falsef(t, duplicate, "duplicate chunk id for section %q", chunk.DocumentTitle)
		ids[chunk.ID] = struct{}{}
	}
	require.Len(t, ids, len(chunks))
}
