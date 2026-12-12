package openshift

import (
	"context"
	"testing"

	"github.com/metallb/metallb-operator/pkg/params"
	openshiftconfigv1 "github.com/openshift/api/config/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestCnoSupportsFRRK8s(t *testing.T) {
	tests := []struct {
		name      string
		cno       *openshiftconfigv1.ClusterOperator
		expected  bool
		shouldErr bool
	}{
		{
			name: "old version",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "operator",
							Version: "4.16.0",
						},
					},
				},
			},
			expected: false,
		}, {
			name: "exact same version",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "operator",
							Version: "4.17.0",
						},
					},
				},
			},
			expected: true,
		}, {
			name: "greater version",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "operator",
							Version: "4.17.5",
						},
					},
				},
			},
			expected: true,
		}, {
			name: "invalid version",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "operator",
							Version: "4.17.5.6.7.8.9.fooo",
						},
					},
				},
			},
			shouldErr: true,
		}, {
			name: "no operator version",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "hello",
							Version: "4.17.5.6.7.8.9.fooo",
						}, {
							Name:    "world",
							Version: "4.17.5.6.7.8.9.fooo",
						},
					},
				},
			},
			shouldErr: true,
		},
		{
			name: "nightly",
			cno: &openshiftconfigv1.ClusterOperator{
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "hello",
							Version: "4.17.5.6.7.8.9.fooo",
						}, {
							Name:    "operator",
							Version: "4.17.0-0.nightly-2024-07-17-18340",
						},
					},
				},
			},
			expected: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			envConfig := params.EnvConfig{CNOMinFRRK8sVersion: "4.17.0-0"}
			supports, err := cnoSupportsFRRK8s(test.cno, envConfig)
			if test.shouldErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !test.shouldErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if supports != test.expected {
				t.Fatalf("supports %v different from expected: %v", supports, test.expected)
			}
		})
	}
}

func TestSupportsFRRK8sMinVersion(t *testing.T) {
	tests := []struct {
		name       string
		minVersion string
		expectErr  bool
		expected   bool
	}{
		{
			name:       "min version not set",
			minVersion: "",
			expectErr:  true,
		}, {
			name:       "min version with a leading zero in the pre release",
			minVersion: "4.17.0-01",
			expectErr:  true,
		}, {
			name:       "min version lower than the network operator one",
			minVersion: "4.17.0-0",
			expected:   true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cno := &openshiftconfigv1.ClusterOperator{
				ObjectMeta: metav1.ObjectMeta{Name: "network"},
				Status: openshiftconfigv1.ClusterOperatorStatus{
					Versions: []openshiftconfigv1.OperandVersion{
						{
							Name:    "operator",
							Version: "4.17.5",
						},
					},
				},
			}
			scheme := runtime.NewScheme()
			if err := openshiftconfigv1.AddToScheme(scheme); err != nil {
				t.Fatalf("failed to add the openshift config scheme: %v", err)
			}
			cli := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cno).Build()

			supports, err := SupportsFRRK8s(context.Background(), cli, params.EnvConfig{CNOMinFRRK8sVersion: test.minVersion})
			if test.expectErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !test.expectErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if supports != test.expected {
				t.Fatalf("supports %v different from expected: %v", supports, test.expected)
			}
		})
	}
}
