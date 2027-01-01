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
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/internal/domain"
)

// TestChunkDeltaAndDiscarding covers the delta and discarding cycle of a sync run:
// chunks of an unchanged document are only touched, a chunk whose content changed is
// replaced, and a chunk of a document that vanished from disk is discarded. It also
// pins down that touching keeps the chunk hash and the vector payload untouched.
func TestChunkDeltaAndDiscarding(t *testing.T) {
	vectorDB, provider := testVectorDB(t)
	defer vectorDB.Close()

	store := "teststore"
	now := domain.Timestamp(time.Now())
	newChunk := func(path, chunkHash, content string) *domain.Chunk {
		return &domain.Chunk{
			ID:            uuid.NewString(),
			Store:         store,
			Path:          path,
			ChunkIndex:    0,
			ChunkHash:     chunkHash,
			LastSync:      domain.Timestamp(now),
			DocumentTitle: "A document about everything",
			HeadingPath:   []string{"A document about everything"},
			Tags:          []string{},
			Links:         []string{},
			Content:       content,
		}
	}
	kept := newChunk("a.md", "hash-kept", "unchanged content")
	changed := newChunk("a.md", "hash-before", "content before the change")
	vanished := newChunk("b.md", "hash-vanished", "content of a document that is gone")
	for _, chunk := range []*domain.Chunk{kept, changed, vanished} {
		vector, err := provider.Embed(t.Context(), chunk.Content)
		require.NoError(t, err)
		require.NoError(t, vectorDB.UpsertChunk(t.Context(), chunk, vector...))
	}

	stored, err := vectorDB.LookupChunks(t.Context(), []string{kept.ID, changed.ID, vanished.ID})
	require.NoError(t, err)
	require.Len(t, stored, 3)
	require.Equal(t, "hash-kept", stored[kept.ID].ChunkHash)

	// Next run, an hour later: the chunk of a.md that is still current is only
	// touched, b.md is no longer on disk and one section of a.md was rewritten.
	next := domain.Timestamp(now.Add(time.Hour))
	require.NoError(t, vectorDB.TouchChunks(t.Context(), []string{kept.ID}, next))
	changed.ChunkHash = "hash-after"
	changed.Content = "content after the change"
	changed.LastSync = domain.Timestamp(next)
	vector, err := provider.Embed(t.Context(), changed.Content)
	require.NoError(t, err)
	require.NoError(t, vectorDB.UpsertChunk(t.Context(), changed, vector...))

	require.NoError(t, vectorDB.DeleteExpiredChunks(t.Context(), store, next))

	count, err := vectorDB.CountChunks(t.Context(), &store)
	require.NoError(t, err)
	require.Equal(t, uint64(2), count)

	stored, err = vectorDB.LookupChunks(t.Context(), []string{kept.ID, changed.ID, vanished.ID})
	require.NoError(t, err)
	require.Len(t, stored, 2)
	_, found := stored[vanished.ID]
	require.False(t, found, "chunk of a vanished document must be discarded")
	require.Equal(t, "hash-kept", stored[kept.ID].ChunkHash, "touching must not rewrite the chunk hash")
	require.Equal(t, kept.Content, stored[kept.ID].Content, "touching must not rewrite the payload")
	require.Equal(t, "hash-after", stored[changed.ID].ChunkHash)
}

// TestDiscardRequiresNormalizedBound is a guard rail, not a feature: it pins down why
// every sync timestamp has to pass domain.Timestamp. The payload stores whole
// seconds, so a bound taken from a raw time.Now() is more precise than the stored
// value and discards the chunks of the current run along with the stale ones.
func TestDiscardRequiresNormalizedBound(t *testing.T) {
	vectorDB, provider := testVectorDB(t)
	defer vectorDB.Close()

	store := "teststore"
	now := domain.Timestamp(time.Now())
	chunk := &domain.Chunk{
		ID:            uuid.NewString(),
		Store:         store,
		Path:          "a.md",
		ChunkIndex:    0,
		ChunkHash:     "hash",
		LastSync:      domain.Timestamp(now),
		DocumentTitle: "A document about everything",
		HeadingPath:   []string{"A document about everything"},
		Tags:          []string{},
		Links:         []string{},
		Content:       "content",
	}
	vector, err := provider.Embed(t.Context(), chunk.Content)
	require.NoError(t, err)
	require.NoError(t, vectorDB.UpsertChunk(t.Context(), chunk, vector...))

	// Still the same second, but later than the second the payload can store. Qdrant
	// compares datetimes finer than that, so this bound is "later" and the chunk is
	// discarded: the same happens to a raw time.Now(), whose sub-second part is
	// non-zero in practically every call.
	require.NoError(t, vectorDB.DeleteExpiredChunks(t.Context(), store, now.Add(time.Microsecond)))

	count, err := vectorDB.CountChunks(t.Context(), &store)
	require.NoError(t, err)
	require.Equal(t, uint64(0), count, "an unnormalized bound discards chunks written in the same second")
}
