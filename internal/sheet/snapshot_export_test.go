package sheet

// NewMemorySnapshotStoreForTest exposes the memory driver to the external test package.
func NewMemorySnapshotStoreForTest(maxBytes int64) SnapshotStore {
	return newMemorySnapshotStore(maxBytes)
}

// WithSnapshotSweepBatchForTest returns a copy of a postgres driver that sweeps n rows per batch.
func WithSnapshotSweepBatchForTest(s SnapshotStore, n int64) SnapshotStore {
	p := *s.(*postgresSnapshotStore)
	p.sweepBatch = n
	return &p
}

// NewPostgresSnapshotStoreForTest exposes a postgres driver with no connection, for code that must never touch it.
func NewPostgresSnapshotStoreForTest() SnapshotStore {
	return newPostgresSnapshotStore(nil, "", "")
}
