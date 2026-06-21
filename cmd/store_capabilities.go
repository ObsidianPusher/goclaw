package cmd

import (
	"context"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type chunkConfigUpdater interface {
	UpdateChunkConfig(maxChunkLen, chunkOverlap int)
}

type embeddingBackfiller interface {
	BackfillEmbeddings(ctx context.Context) (int, error)
}

type taskEmbeddingBackfiller interface {
	SetEmbeddingProvider(provider store.EmbeddingProvider)
	BackfillTaskEmbeddings(ctx context.Context) (int, error)
}

type kgEmbeddingBackfiller interface {
	SetEmbeddingProvider(provider store.EmbeddingProvider)
	BackfillKGEmbeddings(ctx context.Context) (int, error)
}
