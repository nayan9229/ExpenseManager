package connectionstore

// blobStore is the Production and Preview branch of FromEnv: the Blob
// Connection Store for the store identified by storeID (BLOB_STORE_ID, blank
// when the deployment has none), and whether there is one. There is no Blob
// adapter yet, so there never is.
func blobStore(storeID string) (Store, bool) {
	return nil, false
}
