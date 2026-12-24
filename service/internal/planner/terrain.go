package planner

import (
	"errors"
	"strings"
)

// TerrainEvidence records what is established about an access estimate.
// Missing evidence lowers confidence. Hard exclusions are checked separately.
type TerrainEvidence struct {
	MappedTerrain   bool
	KnownSurface    bool
	KnownBarriers   bool
	ClearStructures bool // Bridge and tunnel relationships are unambiguous.
	KnownLevels     bool

	// Only walking estimates rely on these inputs (FR-068).
	ConnectedPath   bool
	CompleteProfile bool
	RoutedDistance  bool
}

// weak reports whether any applicable terrain evidence is missing (FR-082).
func (e TerrainEvidence) weak(walking bool) bool {
	if !e.MappedTerrain || !e.KnownSurface || !e.KnownBarriers || !e.ClearStructures || !e.KnownLevels {
		return true
	}
	return walking && (!e.ConnectedPath || !e.CompleteProfile || !e.RoutedDistance)
}

// ConfidenceLabels names the deployment's access confidence levels.
// Uncertain is lower than Supported regardless of label text (NFR-006).
type ConfidenceLabels struct {
	Supported string
	Uncertain string
}

func (l ConfidenceLabels) level(e TerrainEvidence, walking bool) (string, error) {
	if strings.TrimSpace(l.Supported) == "" || strings.TrimSpace(l.Uncertain) == "" || strings.TrimSpace(l.Supported) == strings.TrimSpace(l.Uncertain) {
		return "", errors.New("access confidence requires distinct nonblank labels")
	}
	if e.weak(walking) {
		return l.Uncertain, nil
	}
	return l.Supported, nil
}
