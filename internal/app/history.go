package app

import "faultline/internal/store"

// The report command shares these store metadata helpers. The retired History
// overview/detail application surface is intentionally absent.
type historyStoreJSON struct {
	Mode     store.Mode `json:"mode,omitempty"`
	Backend  string     `json:"backend,omitempty"`
	Path     string     `json:"path,omitempty"`
	Degraded bool       `json:"degraded,omitempty"`
	Warning  string     `json:"warning,omitempty"`
}

func openHistoryStore(storePath string) (store.Store, store.Info, error) {
	cfg, err := store.ResolveConfig(storePath)
	if err != nil {
		return nil, store.Info{}, err
	}
	return store.OpenBestEffort(cfg)
}

func historyStorePayload(info store.Info) historyStoreJSON {
	return historyStoreJSON{Mode: info.Mode, Backend: info.Backend, Path: info.Path, Degraded: info.Degraded, Warning: info.Warning}
}
