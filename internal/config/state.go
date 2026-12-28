package config

import "errors"

// State is everything apish loads on start.
type State struct {
	Settings    Settings
	History     History
	Envs        Environments
	Collections Collections
	Project     Project
}

// LoadState loads all data files. The state is usable even if err is not nil:
// whatever could not be loaded has its default value.
func LoadState() (State, error) {
	var s State
	var errs [5]error
	s.Settings, errs[0] = LoadSettings()
	s.History, errs[1] = LoadHistory()
	s.Envs, errs[2] = LoadEnvs()
	s.Collections, errs[3] = LoadCollections()
	s.Project, errs[4] = LoadProject()
	return s, errors.Join(errs[:]...)
}
