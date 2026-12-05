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
	})
	if err != nil {
		return fmt.Errorf("failed to delete expired chunks (cause: %w)", err)
	}
	return nil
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
