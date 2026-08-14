package project

import "path/filepath"

const (
	DirectoryName        = ".skillwire"
	ConfigFileName       = "skillwire.yaml"
	OverridesFileName    = "overrides.yaml"
	CapabilitiesLockName = "capabilities.lock.json"
	ProfilesLockName     = "profiles.lock.json"
	RunsDirectoryName    = "runs"
	CacheDirectoryName   = "cache"
	ExportsDirectoryName = "exports"
)

type Layout struct {
	Root             string
	Directory        string
	Config           string
	Overrides        string
	CapabilitiesLock string
	ProfilesLock     string
	Runs             string
	Cache            string
	Exports          string
}

func NewLayout(repositoryRoot string) Layout {
	directory := filepath.Join(repositoryRoot, DirectoryName)
	return Layout{
		Root:             repositoryRoot,
		Directory:        directory,
		Config:           filepath.Join(directory, ConfigFileName),
		Overrides:        filepath.Join(directory, OverridesFileName),
		CapabilitiesLock: filepath.Join(directory, CapabilitiesLockName),
		ProfilesLock:     filepath.Join(directory, ProfilesLockName),
		Runs:             filepath.Join(directory, RunsDirectoryName),
		Cache:            filepath.Join(directory, CacheDirectoryName),
		Exports:          filepath.Join(directory, ExportsDirectoryName),
	}
}
