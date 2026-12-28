package domain_test

import (
	"errors"
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestArtifactUnsupportedError_Error_AppendsReason(t *testing.T) {
	err := &domain.ArtifactUnsupportedError{Reason: "no hooks in Acme"}

	want := domain.ErrArtifactUnsupported.Error() + ": no hooks in Acme"
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestArtifactUnsupportedError_Error_WithoutReasonIsSentinelText(t *testing.T) {
	err := &domain.ArtifactUnsupportedError{}

	if got := err.Error(); got != domain.ErrArtifactUnsupported.Error() {
		t.Errorf("Error() = %q, want %q", got, domain.ErrArtifactUnsupported.Error())
	}
}

func TestArtifactUnsupportedError_IsErrArtifactUnsupported(t *testing.T) {
	var err error = &domain.ArtifactUnsupportedError{Reason: "x"}

	if !errors.Is(err, domain.ErrArtifactUnsupported) {
		t.Error("errors.Is(err, ErrArtifactUnsupported) = false, want true")
	}
}
