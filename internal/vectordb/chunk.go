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

package vectordb

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/qdrant/go-client/qdrant"
	"github.com/tdrn-org/mnemosyne/internal/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const knowledgeCollection string = "knowledge"

func (s *Store) knowledgeCollectionUpdates(dimension uint64, reset bool) []schemaUpdate {
	updates := make([]schemaUpdate, 0)
	collectionName := s.collectionName(knowledgeCollection)
	updates = append(updates, &schemaUpdateCollection{
		CollectionName: collectionName,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     dimension,
			Distance: qdrant.Distance_Cosine,
		}),
		Reset: reset,
	})
	updates = append(updates, &schemaUpdateFieldIndex{
		CollectionName: collectionName,
		FieldName:      "store",
		FieldType:      qdrant.FieldType_FieldTypeKeyword.Enum(),
		Reset:          reset,
	})
	updates = append(updates, &schemaUpdateFieldIndex{
		CollectionName: collectionName,
		FieldName:      "path",
		FieldType:      qdrant.FieldType_FieldTypeKeyword.Enum(),
		Reset:          reset,
	})
	updates = append(updates, &schemaUpdateFieldIndex{
		CollectionName: collectionName,
		FieldName:      "last_sync",
		FieldType:      qdrant.FieldType_FieldTypeDatetime.Enum(),
		Reset:          reset,
	})
	return updates
}

func (s *Store) UpsertChunk(ctx context.Context, chunk *domain.Chunk, embedding ...float32) error {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("upserting chunk...", slog.String("collection", collectionName))
	point, err := EncodeToPoint(chunk)
	if err != nil {
		return err
	}
	point.Vectors = qdrant.NewVectors(embedding...)
	_, err = s.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collectionName,
		Points: []*qdrant.PointStruct{
			point,
		},
		Wait: &waitAlways,
	})
	if err != nil {
		return fmt.Errorf("failed to upsert chunk '%s' (cause: %w)", chunk.DocumentTitle, err)
	}
	return nil
}

func (s *Store) TouchChunk(ctx context.Context, chunk *domain.Chunk) error {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("touching chunk...", slog.String("collection", collectionName))

	return nil
}

func (s *Store) SearchChunks(ctx context.Context, store *string, limit *uint64, vector ...float32) ([]domain.Chunk, error) {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("searching chunks...", slog.String("collection", collectionName))
	filter := &qdrant.Filter{}
	if store != nil {
		filter.Must = append(filter.Must, qdrant.NewMatch("store", *store))
	}
	res, err := s.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: collectionName,
		Query:          qdrant.NewQuery(vector...),
		Filter:         filter,
		Limit:          limit,
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to query chunks (cause: %w)", err)
	}
	chunks := make([]domain.Chunk, 0, len(res))
	for _, found := range res {
		chunk := &domain.Chunk{}
		err = DecodeFromPoint(chunk, found)
		if err != nil {
			return nil, fmt.Errorf("failed to decode chunk query result (cause: %w)", err)
		}
		chunk.Score = float32(found.Score)
		chunks = append(chunks, *chunk)
	}
	return chunks, nil
}

// lookupChunksBatchSize bounds the number of ids sent in a single point lookup.
const lookupChunksBatchSize int = 256

// DeleteExpiredChunks discards every chunk of the given store that the current run
// did not touch. now is expected to be normalized via domain.Timestamp: the payload
// stores whole seconds, so a finer bound would discard the chunks this very run has
// just written as well.
func (s *Store) DeleteExpiredChunks(ctx context.Context, store string, now time.Time) error {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("deleting expired chunks...", slog.String("collection", collectionName))
	nowTS := timestamppb.New(now)
	_, err := s.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: collectionName,
		Points: &qdrant.PointsSelector{
			PointsSelectorOneOf: &qdrant.PointsSelector_Filter{
				Filter: &qdrant.Filter{
					Must: []*qdrant.Condition{
						qdrant.NewMatchKeyword("store", store),
						qdrant.NewDatetimeRange(
							"last_sync", &qdrant.DatetimeRange{
								Lt: nowTS,
							},
						),
					},
				},
			},
		},
		Wait: &waitAlways,
	})
	if err != nil {
		return fmt.Errorf("failed to delete expired chunks (cause: %w)", err)
	}
	return nil
}

// LookupChunks returns the stored chunks for the given chunk ids, keyed by chunk
// id. Chunks that are not stored are simply missing from the result. Vectors are
// not fetched: the caller only needs the payload to decide whether a chunk has
// to be embedded again.
func (s *Store) LookupChunks(ctx context.Context, ids []string) (map[string]*domain.Chunk, error) {
	chunks := make(map[string]*domain.Chunk, len(ids))
	if len(ids) == 0 {
		return chunks, nil
	}
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("looking up chunks...", slog.String("collection", collectionName), slog.Int("count", len(ids)))
	for start := 0; start < len(ids); start += lookupChunksBatchSize {
		end := min(start+lookupChunksBatchSize, len(ids))
		pointIDs := make([]*qdrant.PointId, 0, end-start)
		for _, id := range ids[start:end] {
			pointIDs = append(pointIDs, qdrant.NewIDUUID(id))
		}
		res, err := s.client.Get(ctx, &qdrant.GetPoints{
			CollectionName: collectionName,
			Ids:            pointIDs,
			WithPayload:    qdrant.NewWithPayload(true),
		})
		if err != nil {
			return nil, fmt.Errorf("failed to lookup chunks (cause: %w)", err)
		}
		for _, point := range res {
			chunk := &domain.Chunk{}
			if err := DecodeFromPoint(chunk, point); err != nil {
				return nil, err
			}
			chunks[chunk.ID] = chunk
		}
	}
	return chunks, nil
}

// TouchChunks marks the given chunks as seen by updating their last_sync only.
// Payload fields and vectors stay untouched, so a chunk whose content is still
// current never has to be embedded again.
func (s *Store) TouchChunks(ctx context.Context, ids []string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("touching chunks...", slog.String("collection", collectionName), slog.Int("count", len(ids)))
	pointIDs := make([]*qdrant.PointId, 0, len(ids))
	for _, id := range ids {
		pointIDs = append(pointIDs, qdrant.NewIDUUID(id))
	}
	_, err := s.client.SetPayload(ctx, &qdrant.SetPayloadPoints{
		CollectionName: collectionName,
		Payload:        lastSyncPayload(now),
		PointsSelector: qdrant.NewPointsSelectorIDs(pointIDs),
		Wait:           &waitAlways,
	})
	if err != nil {
		return fmt.Errorf("failed to touch chunks (cause: %w)", err)
	}
	return nil
}

// TouchChunksByPath marks every chunk currently stored for the given document as
// seen. This is what keeps the chunks of an unchanged document alive: the
// document delta check skips parsing, so nothing else would refresh their
// last_sync and the end-of-run discarding would treat them as vanished.
func (s *Store) TouchChunksByPath(ctx context.Context, store, path string, now time.Time) error {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("touching chunks...", slog.String("collection", collectionName), slog.String("path", path))
	_, err := s.client.SetPayload(ctx, &qdrant.SetPayloadPoints{
		CollectionName: collectionName,
		Payload:        lastSyncPayload(now),
		PointsSelector: qdrant.NewPointsSelectorFilter(&qdrant.Filter{
			Must: []*qdrant.Condition{
				qdrant.NewMatchKeyword("store", store),
				qdrant.NewMatchKeyword("path", path),
			},
		}),
		Wait: &waitAlways,
	})
	if err != nil {
		return fmt.Errorf("failed to touch chunks of '%s' (cause: %w)", path, err)
	}
	return nil
}

func lastSyncPayload(now time.Time) map[string]*qdrant.Value {
	return qdrant.NewValueMap(map[string]any{"last_sync": encodeDatetime(now)})
}

func (s *Store) CountChunks(ctx context.Context, store *string) (uint64, error) {
	collectionName := s.collectionName(knowledgeCollection)
	s.logger.Info("counting chunks...", slog.String("collection", collectionName))
	filter := &qdrant.Filter{}
	if store != nil {
		filter.Must = append(filter.Must, qdrant.NewMatch("store", *store))
	}
	exact := true
	res, err := s.client.Count(ctx, &qdrant.CountPoints{
		CollectionName: collectionName,
		Filter:         filter,
		Exact:          &exact,
	})
	if err != nil {
		return 0, fmt.Errorf("failed to count chunks (cause: %w)", err)
	}
	return res, nil
}
