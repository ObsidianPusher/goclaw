package cmd

type chunkConfigUpdater interface {
	UpdateChunkConfig(maxChunkLen, chunkOverlap int)
}
