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

	"github.com/stretchr/testify/require"
	"github.com/tdrn-org/mnemosyne/internal/domain"
	"github.com/tdrn-org/mnemosyne/internal/vectordb"
)

func TestDocuments(t *testing.T) {
	vectorDB, _ := testVectorDB(t)
	defer vectorDB.Close()

	path := "document.md"
	document := &domain.Document{
		ID:       vectordb.DocumentID(path),
		Path:     path,
		Hash:     "1234567890",
		LastSync: domain.Timestamp(time.Now()),
	}

	d1, err := vectorDB.LookupDocument(t.Context(), document.Path)
	require.NoError(t, err)
	require.Nil(t, d1)

	err = vectorDB.UpsertDocument(t.Context(), document)
	require.NoError(t, err)

	d2, err := vectorDB.LookupDocument(t.Context(), document.Path)
	require.NoError(t, err)
	require.Equal(t, document, d2)

	err = vectorDB.TouchDocument(t.Context(), document, time.Now())
	require.NoError(t, err)

	count, err := vectorDB.CountDocuments(t.Context(), nil)
	require.NoError(t, err)
	require.Equal(t, uint64(1), count)
}
