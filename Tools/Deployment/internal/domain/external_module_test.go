package domain_test

import (
	"errors"
	"testing"

	"mosaic-deploy/internal/domain"
)

type plainModule struct{ domain.HarnessModule }

type reportingModule struct {
	domain.ExternalHarnessModule
	failure error
}

func (m reportingModule) RunFailure() error { return m.failure }

func TestModuleRunFailure_ExternalModule_ReturnsItsRunFailure(t *testing.T) {
	failure := errors.New("request failed")

	got := domain.ModuleRunFailure(reportingModule{failure: failure})

	if !errors.Is(got, failure) {
		t.Errorf("ModuleRunFailure = %v, want %v", got, failure)
	}
}

func TestModuleRunFailure_ModuleWithoutFailures_ReturnsNil(t *testing.T) {
	cases := map[string]domain.HarnessModule{
		"healthy external module": reportingModule{},
		"other module":            plainModule{},
		"nil":                     nil,
	}
	for name, module := range cases {
		t.Run(name, func(t *testing.T) {
			if got := domain.ModuleRunFailure(module); got != nil {
				t.Errorf("ModuleRunFailure = %v, want nil", got)
			}
		})
	}
}
