// Package embed generates vectors for indexed AEKF records and stores them
// as BLOBs in the SQLite embeddings table.
//
// The default HTTP provider POSTs OpenAI-compatible JSON to /v1/embeddings
// so OpenAI, Ollama, LM Studio, and similar servers work with the same client.
// Populate never edits AEKF files. Search ranks structural query hits by
// dot product against unit-length stored vectors (equivalent to cosine).
package embed
