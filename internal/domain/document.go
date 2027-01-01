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

package domain

import (
	"context"
	"time"
)

type Document struct {
	ID    string `json:"id"`
	Store string `json:"store"`
	Path  string `json:"path"`
	Hash  string `json:"document_hash"`
	// LastSync is updated every time this chunk is synched.
	LastSync time.Time `json:"last_sync"`
}

type DocumentStore interface {
	UpsertDocument(ctx context.Context, document *Document) error
	LookupDocument(ctx context.Context, path string) (*Document, error)
	ReadDocument(ctx context.Context, store, path string, limit *int) (string, error)
}
