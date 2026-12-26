package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	EnvGroundSurveyFile   = "TURFGPS_GROUND_SURVEY_FILE"
	EnvGroundSurveySHA256 = "TURFGPS_GROUND_SURVEY_SHA256"
)

// GroundSurvey pins the reviewed bytes of an independent field survey.
type GroundSurvey struct {
	Path   string
	SHA256 string
}

// LoadGroundSurvey returns nil, nil when both variables are absent.
// Set TURFGPS_GROUND_SURVEY_FILE to the local ground-grade-v1 file and
// TURFGPS_GROUND_SURVEY_SHA256 to its separately trusted lowercase hex digest.
// Recheck the survey for every map publication, even a reload of the same
// extract. File and publication verification happen when opening the survey.
func LoadGroundSurvey(lookup LookupFunc) (*GroundSurvey, error) {
	path, havePath := lookup(EnvGroundSurveyFile)
	digest, haveDigest := lookup(EnvGroundSurveySHA256)
	if !havePath && !haveDigest {
		return nil, nil
	}
	if !havePath || !haveDigest || strings.TrimSpace(path) == "" || digest == "" {
		return nil, fmt.Errorf("set both %s and %s or neither", EnvGroundSurveyFile, EnvGroundSurveySHA256)
	}
	var sum [sha256.Size]byte
	if len(digest) != hex.EncodedLen(len(sum)) || digest != strings.ToLower(digest) {
		return nil, fmt.Errorf("%s must be a lowercase hexadecimal SHA-256 digest", EnvGroundSurveySHA256)
	}
	if _, err := hex.Decode(sum[:], []byte(digest)); err != nil {
		return nil, fmt.Errorf("%s: %w", EnvGroundSurveySHA256, err)
	}
	return &GroundSurvey{Path: path, SHA256: digest}, nil
}
