package index

const schemaVersion = 8

const ddl = `
CREATE TABLE IF NOT EXISTS documents (
	path TEXT PRIMARY KEY,
	digest TEXT NOT NULL DEFAULT '',
	bytes INTEGER NOT NULL,
	records INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS explorations (
	document TEXT NOT NULL,
	id TEXT NOT NULL,
	agent TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT '',
	goal TEXT NOT NULL DEFAULT '',
	raw TEXT NOT NULL,
	line INTEGER NOT NULL,
	PRIMARY KEY (document, id),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS records (
	document TEXT NOT NULL,
	id TEXT NOT NULL,
	type TEXT NOT NULL,
	exploration_id TEXT NOT NULL DEFAULT '',
	text TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT '',
	confidence TEXT NOT NULL DEFAULT '',
	at TEXT NOT NULL DEFAULT '',
	topic TEXT NOT NULL DEFAULT '',
	subject TEXT NOT NULL DEFAULT '',
	provenance TEXT NOT NULL DEFAULT '',
	fields_json TEXT NOT NULL DEFAULT '{}',
	metadata_json TEXT NOT NULL DEFAULT '{}',
	refs_json TEXT NOT NULL DEFAULT '[]',
	raw TEXT NOT NULL,
	line INTEGER NOT NULL,
	PRIMARY KEY (document, id),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS relations (
	document TEXT NOT NULL,
	id TEXT NOT NULL,
	source_id TEXT NOT NULL,
	rel_type TEXT NOT NULL,
	target_id TEXT NOT NULL,
	confidence TEXT NOT NULL DEFAULT '',
	raw TEXT NOT NULL,
	line INTEGER NOT NULL,
	PRIMARY KEY (document, id),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS artifacts (
	document TEXT NOT NULL,
	id TEXT NOT NULL,
	hash TEXT NOT NULL DEFAULT '',
	media_type TEXT NOT NULL DEFAULT '',
	location TEXT NOT NULL DEFAULT '',
	label TEXT NOT NULL DEFAULT '',
	raw TEXT NOT NULL,
	line INTEGER NOT NULL,
	PRIMARY KEY (document, id),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS entities (
	document TEXT NOT NULL,
	id TEXT NOT NULL,
	entity_type TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	canonical_key TEXT NOT NULL DEFAULT '',
	raw TEXT NOT NULL,
	line INTEGER NOT NULL,
	PRIMARY KEY (document, id),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS record_topics (
	document TEXT NOT NULL,
	record_id TEXT NOT NULL,
	topic TEXT NOT NULL,
	PRIMARY KEY (document, record_id, topic),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS models (
	model TEXT PRIMARY KEY,
	dim INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS embeddings (
	document TEXT NOT NULL,
	record_id TEXT NOT NULL,
	text_hash TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	vector BLOB,
	PRIMARY KEY (document, record_id, text_hash, model),
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS freshness (
	document TEXT PRIMARY KEY,
	cache_key TEXT NOT NULL,
	labels TEXT NOT NULL,
	changed TEXT NOT NULL,
	computed_at TEXT NOT NULL,
	FOREIGN KEY (document) REFERENCES documents(path) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS records_type ON records(type);
CREATE INDEX IF NOT EXISTS record_topics_topic ON record_topics(topic);
CREATE INDEX IF NOT EXISTS records_exploration ON records(document, exploration_id);
CREATE INDEX IF NOT EXISTS relations_src ON relations(document, source_id);
CREATE INDEX IF NOT EXISTS relations_tgt ON relations(document, target_id);
CREATE INDEX IF NOT EXISTS embeddings_doc ON embeddings(document);
`
