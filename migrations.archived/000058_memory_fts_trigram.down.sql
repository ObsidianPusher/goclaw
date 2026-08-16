DROP TABLE IF EXISTS memory_chunks_fts;
CREATE VIRTUAL TABLE memory_chunks_fts USING fts5(
    tenant_id UNINDEXED,
    agent_id UNINDEXED,
    user_id UNINDEXED,
    document_id UNINDEXED,
    chunk_id UNINDEXED,
    path,
    text,
    start_line UNINDEXED,
    end_line UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2'
);
