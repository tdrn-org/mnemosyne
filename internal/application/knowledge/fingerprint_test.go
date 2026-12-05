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

package knowledge

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/config"
)

// testEmbedder is a provider.Embedder whose model name can be varied, which is all
// the fingerprint tests need.
type testEmbedder struct {
	model string
}

func (e *testEmbedder) EmbeddingModel() string {
	return e.model
}

func (e *testEmbedder) EmbeddingDimension() uint64 {
	return 8
}

func (e *testEmbedder) Embed(_ context.Context, _ string) ([]float32, error) {
	return make([]float32, 8), nil
}

// TestSyncFingerprint pins down that every part of the sync configuration which
// influences what gets written into the store changes the fingerprint, and that
// spelling out a default does not.
func TestSyncFingerprint(t *testing.T) {
	fingerprint := func(cfg config.MarkdownSourceConfig, model string) string {
		sync := &markdownSync{Cfg: &cfg, embedder: &testEmbedder{model: model}}
		return sync.syncFingerprint()
	}
	base := config.MarkdownSourceConfig{Nature: config.MarkdownNatureObsidian}
	reference := fingerprint(base, "model-a")
	require.NotEmpty(t, reference)
	require.Equal(t, reference, fingerprint(base, "model-a"), "must be stable for the same configuration")
	require.NotEqual(t, reference, fingerprint(base, "model-b"), "the embedding model must change it")

	otherTemplate := base
	otherTemplate.ChunkRenderTemplate = "{{.Content}}"
	require.NotEqual(t, reference, fingerprint(otherTemplate, "model-a"), "the render template must change it")

	otherTokenLimit := base
	otherTokenLimit.ChunkTokenLimit = 128
	require.NotEqual(t, reference, fingerprint(otherTokenLimit, "model-a"), "the token limit must change it")

	otherNature := base
	otherNature.Nature = config.MarkdownNatureSilverBullet
	require.NotEqual(t, reference, fingerprint(otherNature, "model-a"), "the nature must change it")

	explicitDefaults := base
	explicitDefaults.ChunkTokenLimit = DefaultTokenLimit
	explicitDefaults.ChunkRenderTemplate = DefaultRenderTemplate
	require.Equal(t, reference, fingerprint(explicitDefaults, "model-a"), "explicit defaults must equal the implicit ones")
}
