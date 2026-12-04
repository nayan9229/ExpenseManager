package connectionstore

// localFileStore is the local-development branch of FromEnv: the local-file
// Connection Store, and whether this is a developer's machine. There is no
// local-file adapter yet, so it never is.
func localFileStore() (Store, bool) {
	return nil, false
}
