package android

type Coverage int

const (
	CoverageFull Coverage = iota
	CoverageUsedMethods
	CoverageUsedObjects
)
