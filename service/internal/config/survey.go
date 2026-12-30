package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	EnvGroundSurveyFile    = "TURFGPS_GROUND_SURVEY_FILE"
	EnvGroundSurveySHA256  = "TURFGPS_GROUND_SURVEY_SHA256"
	EnvWalkClearanceFile   = "TURFGPS_WALK_CLEARANCE_FILE"
	EnvWalkClearanceSHA256 = "TURFGPS_WALK_CLEARANCE_SHA256"
	EnvStopEvidenceFile    = "TURFGPS_STOP_EVIDENCE_FILE"
	EnvStopEvidenceSHA256  = "TURFGPS_STOP_EVIDENCE_SHA256"
	EnvObstaclesFile       = "TURFGPS_OBSTACLES_FILE"
	EnvObstaclesSHA256     = "TURFGPS_OBSTACLES_SHA256"
)

func LoadObstacles(lookup LookupFunc) (*EvidenceFile, error) {
	return evidenceFile(lookup, EnvObstaclesFile, EnvObstaclesSHA256)
}

func LoadStopEvidence(lookup LookupFunc) (*EvidenceFile, error) {
	return evidenceFile(lookup, EnvStopEvidenceFile, EnvStopEvidenceSHA256)
}

// EvidenceFile pins the reviewed bytes of an independent observation file.
type EvidenceFile struct {
	Path   string
	SHA256 string
}

// LoadGroundSurvey returns nil, nil when both variables are absent.
// Set TURFGPS_GROUND_SURVEY_FILE to the local ground-grade-v1 file and
// TURFGPS_GROUND_SURVEY_SHA256 to its separately trusted lowercase hex digest.
// Recheck the survey for every map publication, even a reload of the same
// extract. File and publication verification happen when opening the survey.
func LoadGroundSurvey(lookup LookupFunc) (*EvidenceFile, error) {
	return evidenceFile(lookup, EnvGroundSurveyFile, EnvGroundSurveySHA256)
}

// LoadWalkClearance reads the independent directional review file and its pin.
func LoadWalkClearance(lookup LookupFunc) (*EvidenceFile, error) {
	return evidenceFile(lookup, EnvWalkClearanceFile, EnvWalkClearanceSHA256)
}

func evidenceFile(lookup LookupFunc, fileKey, digestKey string) (*EvidenceFile, error) {
	path, havePath := lookup(fileKey)
	digest, haveDigest := lookup(digestKey)
	if !havePath && !haveDigest {
		return nil, nil
	}
	if !havePath || !haveDigest || strings.TrimSpace(path) == "" || digest == "" {
		return nil, fmt.Errorf("set both %s and %s or neither", fileKey, digestKey)
	}
	var sum [sha256.Size]byte
	if len(digest) != hex.EncodedLen(len(sum)) || digest != strings.ToLower(digest) {
		return nil, fmt.Errorf("%s must be a lowercase hexadecimal SHA-256 digest", digestKey)
	}
	if _, err := hex.Decode(sum[:], []byte(digest)); err != nil {
		return nil, fmt.Errorf("%s: %w", digestKey, err)
	}
	return &EvidenceFile{Path: path, SHA256: digest}, nil
}
