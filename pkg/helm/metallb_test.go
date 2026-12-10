/*


Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package helm

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	metallbv1beta1 "github.com/metallb/metallb-operator/api/v1beta1"
	"github.com/metallb/metallb-operator/pkg/params"
	. "github.com/onsi/gomega"
	helmchart "helm.sh/helm/v4/pkg/chart"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

var update = flag.Bool("update", false, "update .golden files")

const (
	invalidMetalLBChartPath = "../../bindata/deployment/no-helm"
	metalLBChartPath        = "../../bindata/deployment/helm/metallb"
	metalLBChartName        = "metallb"
	MetalLBTestNameSpace    = "metallb-test-namespace"
	speakerDaemonSet        = "speaker"
	controllerDeployment    = "controller"
)

var defaultEnvConfig = params.EnvConfig{
	SpeakerImage: params.ImageInfo{
		Repo: "quay.io/metallb/speaker",
		Tag:  "v0.0.0",
	},
	ControllerImage: params.ImageInfo{
		Repo: "quay.io/metallb/controller",
		Tag:  "v0.0.0",
	},
	FRRImage: params.ImageInfo{
		Repo: "frrouting/frr",
		Tag:  "v7.5.1",
	},
	FRRK8sImage: params.ImageInfo{
		Repo: "quay.io/metallb/frr-k8s",
		Tag:  "v0.0.8",
	},
	MetricsPort:                9120,
	LivenessPort:               17472,
	FRRMetricsPort:             9121,
	MLBindPort:                 7946,
	FRRK8sMetricsPort:          7572,
	FRRK8sFRRMetricsPort:       7573,
	SecureFRRK8sFRRMetricsPort: 9141,
	Namespace:                  "metallb-test-namespace",
}

func TestLoadMetalLBChart(t *testing.T) {
	g := NewGomegaWithT(t)
	_, err := NewMetalLBChart(invalidMetalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).NotTo(BeNil())
	chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).To(BeNil())
	g.Expect(chart.chart).NotTo(BeNil())
	chartAccessor, err := helmchart.NewAccessor(chart.chart)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(chartAccessor.Name()).To(Equal(metalLBChartName))
}

func TestParseMetalLBChartWithCustomValues(t *testing.T) {
	g := NewGomegaWithT(t)
	chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).To(BeNil())
	speakerTolerations := []v1.Toleration{
		{
			Key:      "example1",
			Operator: v1.TolerationOpExists,
			Effect:   v1.TaintEffectNoExecute,
		},
	}
	speakerNodeSelector := map[string]string{"kubernetes.io/os": "linux", "node-role.kubernetes.io/worker": "true"}
	controllerTolerations := []v1.Toleration{
		{
			Key:      "example2",
			Operator: v1.TolerationOpExists,
			Effect:   v1.TaintEffectNoExecute,
		},
	}
	loadBalancerClass := "metallb.universe.tf/metallb"
	controllerNodeSelector := map[string]string{"kubernetes.io/os": "linux", "node-role.kubernetes.io/worker": "true"}
	controllerConfig := &metallbv1beta1.Config{
		PriorityClassName: "high-priority",
		RuntimeClassName:  "cri-o",
		Annotations:       map[string]string{"unittest": "controller"},
		Resources:         &v1.ResourceRequirements{Limits: map[v1.ResourceName]resource.Quantity{v1.ResourceCPU: *resource.NewMilliQuantity(100, resource.DecimalSI)}},
		Affinity: &v1.Affinity{PodAffinity: &v1.PodAffinity{RequiredDuringSchedulingIgnoredDuringExecution: []v1.PodAffinityTerm{{LabelSelector: &metav1.LabelSelector{
			MatchLabels: map[string]string{
				"app": "metallb",
			}}}}}},
	}
	speakerConfig := &metallbv1beta1.Config{
		PriorityClassName: "high-priority",
		RuntimeClassName:  "cri-o",
		Annotations:       map[string]string{"unittest": "speaker"},
		Resources:         &v1.ResourceRequirements{Limits: map[v1.ResourceName]resource.Quantity{v1.ResourceCPU: *resource.NewMilliQuantity(200, resource.DecimalSI)}},
		Affinity: &v1.Affinity{PodAffinity: &v1.PodAffinity{RequiredDuringSchedulingIgnoredDuringExecution: []v1.PodAffinityTerm{{LabelSelector: &metav1.LabelSelector{
			MatchLabels: map[string]string{
				"app": "metallb",
			}}}}}},
	}
	metallb := &metallbv1beta1.MetalLB{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "metallb",
			Namespace: MetalLBTestNameSpace,
		},
		Spec: metallbv1beta1.MetalLBSpec{
			SpeakerNodeSelector:    speakerNodeSelector,
			SpeakerTolerations:     speakerTolerations,
			ControllerNodeSelector: controllerNodeSelector,
			ControllerTolerations:  controllerTolerations,
			ControllerConfig:       controllerConfig,
			SpeakerConfig:          speakerConfig,
			LoadBalancerClass:      loadBalancerClass,
			BGPBackend:             metallbv1beta1.NativeMode,
		},
	}

	objs, err := chart.Objects(defaultEnvConfig, metallb)
	g.Expect(err).To(BeNil())
	var isSpeakerFound, isControllerFound bool
	for _, obj := range objs {
		objKind := obj.GetKind()
		if objKind == "DaemonSet" {
			g.Expect(obj.GetName()).To(Equal(speakerDaemonSet))
			speaker := appsv1.DaemonSet{}
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.UnstructuredContent(), &speaker)
			g.Expect(err).To(BeNil())
			g.Expect(speaker.GetName()).To(Equal(speakerDaemonSet))
			g.Expect(speaker.Spec.Template.Spec.Tolerations).To(Equal([]v1.Toleration{
				{
					Key:               "node-role.kubernetes.io/master",
					Operator:          "Exists",
					Value:             "",
					Effect:            "NoSchedule",
					TolerationSeconds: nil,
				},
				{
					Key:               "node-role.kubernetes.io/control-plane",
					Operator:          "Exists",
					Value:             "",
					Effect:            "NoSchedule",
					TolerationSeconds: nil,
				},
				{
					Key:      "example1",
					Operator: v1.TolerationOpExists,
					Effect:   v1.TaintEffectNoExecute,
				},
			}))
			g.Expect(speaker.Spec.Template.Spec.NodeSelector).To(Equal(speakerNodeSelector))
			g.Expect(speaker.Spec.Template.Spec.PriorityClassName).To(Equal("high-priority"))
			g.Expect(*speaker.Spec.Template.Spec.RuntimeClassName).To(Equal("cri-o"))
			g.Expect(speaker.Spec.Template.Annotations["unittest"]).To(Equal("speaker"))
			g.Expect(speaker.Spec.Template.Spec.Affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution[0].LabelSelector.MatchLabels["app"]).To(Equal("metallb"))
			var speakerContainerFound bool
			for _, container := range speaker.Spec.Template.Spec.Containers {
				if container.Name == "speaker" {
					g.Expect(container.Resources).NotTo(BeNil())
					g.Expect(container.Resources.Limits.Cpu().MilliValue()).To(Equal(int64(200)))
					g.Expect(container.Args).To(ContainElement("--lb-class=metallb.universe.tf/metallb"))
					speakerContainerFound = true
				}
			}
			g.Expect(speakerContainerFound).To(BeTrue())
			isSpeakerFound = true
		}
		if objKind == "Deployment" {
			g.Expect(obj.GetName()).To(Equal(controllerDeployment))
			controller := appsv1.Deployment{}
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.UnstructuredContent(), &controller)
			g.Expect(err).To(BeNil())
			g.Expect(controller.GetName()).To(Equal(controllerDeployment))
			g.Expect(controller.Spec.Template.Spec.Tolerations).To(Equal([]v1.Toleration{
				{
					Key:      "example2",
					Operator: v1.TolerationOpExists,
					Effect:   v1.TaintEffectNoExecute,
				},
			}))
			g.Expect(controller.Spec.Template.Spec.NodeSelector).To(Equal(controllerNodeSelector))
			g.Expect(controller.Spec.Template.Spec.PriorityClassName).To(Equal("high-priority"))
			g.Expect(*controller.Spec.Template.Spec.RuntimeClassName).To(Equal("cri-o"))
			g.Expect(controller.Spec.Template.Annotations["unittest"]).To(Equal("controller"))
			g.Expect(controller.Spec.Template.Spec.Affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution[0].LabelSelector.MatchLabels["app"]).To(Equal("metallb"))
			var controllerContainerFound bool
			for _, container := range controller.Spec.Template.Spec.Containers {
				if container.Name == "controller" {
					g.Expect(container.Resources).NotTo(BeNil())
					g.Expect(container.Resources.Limits.Cpu().MilliValue()).To(Equal(int64(100)))
					controllerContainerFound = true
				}
			}
			g.Expect(controllerContainerFound).To(BeTrue())
			isControllerFound = true
		}
	}
	g.Expect(isSpeakerFound).To(BeTrue())
	g.Expect(isControllerFound).To(BeTrue())
}

func TestSecretPassthrough(t *testing.T) {
	tests := []struct {
		name              string
		secretPassthrough bool
		expectFlag        bool
	}{
		{"enabled", true, true},
		{"disabled", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGomegaWithT(t)
			chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
			g.Expect(err).To(BeNil())

			metallb := &metallbv1beta1.MetalLB{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "metallb",
					Namespace: MetalLBTestNameSpace,
				},
				Spec: metallbv1beta1.MetalLBSpec{
					BGPBackend: metallbv1beta1.FRRK8sExternalMode,
					FRRK8SConfig: &metallbv1beta1.FRRK8SConfig{
						Namespace:         "frr-k8s-external-namespace",
						SecretPassthrough: tt.secretPassthrough,
					},
				},
			}

			objs, err := chart.Objects(defaultEnvConfig, metallb)
			g.Expect(err).To(BeNil())
			var speakerFound bool
			for _, obj := range objs {
				if obj.GetKind() == "DaemonSet" && obj.GetName() == speakerDaemonSet {
					speaker := appsv1.DaemonSet{}
					err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.UnstructuredContent(), &speaker)
					g.Expect(err).To(BeNil())
					for _, container := range speaker.Spec.Template.Spec.Containers {
						if container.Name == "speaker" {
							if tt.expectFlag {
								g.Expect(container.Args).To(ContainElement("--frrk8s-secret-passthrough"))
							} else {
								g.Expect(container.Args).NotTo(ContainElement("--frrk8s-secret-passthrough"))
							}
							g.Expect(container.Args).To(ContainElement("--frrk8s-namespace=frr-k8s-external-namespace"))
							speakerFound = true
						}
					}
				}
			}
			g.Expect(speakerFound).To(BeTrue())
		})
	}
}

func TestSpeakerGratuitousARPInterval(t *testing.T) {
	tests := []struct {
		name      string
		interval  *metav1.Duration
		expectArg string
		expectSet bool
	}{
		{"unset", nil, "", false},
		{"set", &metav1.Duration{Duration: 5 * time.Second}, "--gratuitous-arp-interval=5", true},
		{"minutes", &metav1.Duration{Duration: 2 * time.Minute}, "--gratuitous-arp-interval=120", true},
		{"fractional truncated", &metav1.Duration{Duration: 1500 * time.Millisecond}, "--gratuitous-arp-interval=1", true},
		{"zero", &metav1.Duration{Duration: 0}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGomegaWithT(t)
			chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
			g.Expect(err).To(BeNil())

			metallb := &metallbv1beta1.MetalLB{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "metallb",
					Namespace: MetalLBTestNameSpace,
				},
				Spec: metallbv1beta1.MetalLBSpec{
					SpeakerGratuitousARPInterval: tt.interval,
				},
			}

			objs, err := chart.Objects(defaultEnvConfig, metallb)
			g.Expect(err).To(BeNil())
			var speakerFound bool
			for _, obj := range objs {
				if obj.GetKind() == "DaemonSet" && obj.GetName() == speakerDaemonSet {
					speaker := appsv1.DaemonSet{}
					err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.UnstructuredContent(), &speaker)
					g.Expect(err).To(BeNil())
					for _, container := range speaker.Spec.Template.Spec.Containers {
						if container.Name == "speaker" {
							if tt.expectSet {
								g.Expect(container.Args).To(ContainElement(tt.expectArg))
							} else {
								for _, a := range container.Args {
									g.Expect(a).NotTo(HavePrefix("--gratuitous-arp-interval"))
								}
							}
							speakerFound = true
						}
					}
				}
			}
			g.Expect(speakerFound).To(BeTrue())
		})
	}
}

func TestParseOCPSecureMetrics(t *testing.T) {
	g := NewGomegaWithT(t)

	chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).To(BeNil())
	metallb := &metallbv1beta1.MetalLB{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "metallb",
			Namespace: MetalLBTestNameSpace,
		},
		Spec: metallbv1beta1.MetalLBSpec{
			BGPBackend: metallbv1beta1.FRRMode,
		},
	}

	envConfig := defaultEnvConfig
	envConfig.DeployServiceMonitors = true
	envConfig.IsOpenshift = true
	envConfig.MetricsPort = 9998
	envConfig.FRRMetricsPort = 9999

	objs, err := chart.Objects(envConfig, metallb)
	g.Expect(err).To(BeNil())
	for _, obj := range objs {
		objKind := obj.GetKind()
		if objKind == "DaemonSet" {
			err = validateObject("ocp-metrics", "speaker", obj)
			if err != nil {
				t.Fatalf("test ocp-metrics-speaker failed. %s", err)
			}
		}
		if objKind == "ServiceMonitor" {
			err = validateObject("ocp-metrics", obj.GetName(), obj)
			if err != nil {
				t.Fatalf("test ocp-metrics-%s failed. %s", obj.GetName(), err)
			}
		}
		if objKind == "Deployment" {
			err = validateObject("ocp-metrics", "controller", obj)
			if err != nil {
				t.Fatalf("test ocp-metrics-controller failed. %s", err)
			}
		}
	}
}

func TestParseSecureMetrics(t *testing.T) {

	g := NewGomegaWithT(t)
	chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).To(BeNil())
	metallb := &metallbv1beta1.MetalLB{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "metallb",
			Namespace: MetalLBTestNameSpace,
		},
		Spec: metallbv1beta1.MetalLBSpec{
			BGPBackend: metallbv1beta1.FRRMode,
		},
	}

	envConfig := defaultEnvConfig
	envConfig.DeployServiceMonitors = true

	objs, err := chart.Objects(envConfig, metallb)
	g.Expect(err).To(BeNil())
	for _, obj := range objs {
		objKind := obj.GetKind()
		if objKind == "DaemonSet" {
			err = validateObject("vanilla-metrics", "speaker", obj)
			if err != nil {
				t.Fatalf("test vanilla-metrics-speaker failed. %s", err)
			}
		}
		if objKind == "ServiceMonitor" {
			err = validateObject("vanilla-metrics", obj.GetName(), obj)
			if err != nil {
				t.Fatalf("test vanilla-metrics-%s failed. %s", obj.GetName(), err)
			}
		}
	}
}

func TestNetworkPolicies(t *testing.T) {
	g := NewGomegaWithT(t)

	chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
	g.Expect(err).To(BeNil())

	metallb := &metallbv1beta1.MetalLB{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "metallb",
			Namespace: MetalLBTestNameSpace,
		},
		Spec: metallbv1beta1.MetalLBSpec{
			BGPBackend: metallbv1beta1.FRRMode,
		},
	}

	envConfig := defaultEnvConfig
	values := netpolValues(envConfig)
	g.Expect(values["enabled"]).To(BeTrue())
	objs, err := chart.Objects(envConfig, metallb)
	g.Expect(err).To(BeNil())
	var networkPolicyFound bool
	for _, obj := range objs {
		if obj.GetKind() == "NetworkPolicy" {
			networkPolicyFound = true
			g.Expect(obj.GetName()).To(Equal("controller"))
			g.Expect(obj.GetNamespace()).To(Equal(MetalLBTestNameSpace))
			break
		}
	}
	g.Expect(networkPolicyFound).To(BeTrue())

	envConfig = defaultEnvConfig
	envConfig.DisableNetworkPolicies = true
	values = netpolValues(envConfig)
	g.Expect(values["enabled"]).To(BeFalse())
	objs, err = chart.Objects(envConfig, metallb)
	g.Expect(err).To(BeNil())
	networkPolicyFound = false
	for _, obj := range objs {
		if obj.GetKind() == "NetworkPolicy" {
			networkPolicyFound = true
			break
		}
	}
	g.Expect(networkPolicyFound).To(BeFalse())
}

func TestSpeakerSCCOnOpenShift(t *testing.T) {
	tests := []struct {
		name          string
		isOpenshift   bool
		speakerConfig *metallbv1beta1.Config
		expectSCC     bool
	}{
		{"OCP includes SCC and annotation", true, nil, true},
		{"non-OCP excludes SCC and annotation", false, nil, false},
		{"OCP keeps the annotation with a speaker config", true, &metallbv1beta1.Config{PriorityClassName: "high-priority"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGomegaWithT(t)
			chart, err := NewMetalLBChart(metalLBChartPath, metalLBChartName, MetalLBTestNameSpace, nil)
			g.Expect(err).To(BeNil())

			metallb := &metallbv1beta1.MetalLB{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "metallb",
					Namespace: MetalLBTestNameSpace,
				},
				Spec: metallbv1beta1.MetalLBSpec{
					SpeakerConfig: tt.speakerConfig,
				},
			}

			envConfig := defaultEnvConfig
			envConfig.IsOpenshift = tt.isOpenshift

			objs, err := chart.Objects(envConfig, metallb)
			g.Expect(err).To(BeNil())

			var sccFound, annotationFound bool
			for _, obj := range objs {
				if obj.GetKind() == "SecurityContextConstraints" && obj.GetName() == "metallb-speaker" {
					sccFound = true
					hostNet, _, _ := unstructured.NestedBool(obj.Object, "allowHostNetwork")
					g.Expect(hostNet).To(BeTrue())
					hostPorts, _, _ := unstructured.NestedBool(obj.Object, "allowHostPorts")
					g.Expect(hostPorts).To(BeTrue())
					privEsc, _, _ := unstructured.NestedBool(obj.Object, "allowPrivilegeEscalation")
					g.Expect(privEsc).To(BeFalse())
					privContainer, _, _ := unstructured.NestedBool(obj.Object, "allowPrivilegedContainer")
					g.Expect(privContainer).To(BeFalse())
					caps, _, _ := unstructured.NestedStringSlice(obj.Object, "allowedCapabilities")
					g.Expect(caps).To(ConsistOf("NET_RAW"))
					dropCaps, _, _ := unstructured.NestedStringSlice(obj.Object, "requiredDropCapabilities")
					g.Expect(dropCaps).To(ConsistOf("ALL"))
				}
				if obj.GetKind() == "DaemonSet" && obj.GetName() == "speaker" {
					ann, _, _ := unstructured.NestedStringMap(obj.Object, "spec", "template", "metadata", "annotations")
					if ann["openshift.io/required-scc"] == "metallb-speaker" {
						annotationFound = true
					}
				}
			}
			g.Expect(sccFound).To(Equal(tt.expectSCC))
			g.Expect(annotationFound).To(Equal(tt.expectSCC))
		})
	}
}

func validateObject(testcase, name string, obj *unstructured.Unstructured) error {
	goldenFile := filepath.Join("testdata", testcase+"-"+name+".golden")
	j, err := json.MarshalIndent(obj, "", "    ")
	if err != nil {
		return err
	}
	if *update {
		if err := os.WriteFile(goldenFile, j, 0644); err != nil {
			return err
		}
	}

	expected, err := os.ReadFile(goldenFile)
	if err != nil {
		return err
	}

	if !cmp.Equal(expected, j) {
		return fmt.Errorf("unexpected manifest (-want +got):\n%s", cmp.Diff(string(expected), string(j)))
	}
	return nil
}
