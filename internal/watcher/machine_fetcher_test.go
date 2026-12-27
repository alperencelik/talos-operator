/*
Copyright 2025.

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

package watcher

import (
	"context"
	"testing"
	"time"

	externalwatcher "github.com/alperencelik/kube-external-watcher/watcher"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"k8s.io/client-go/util/workqueue"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	talosv1alpha1 "github.com/alperencelik/talos-operator/api/v1alpha1"
)

const (
	testNamespace      = "default"
	testDesiredVersion = "v1.9.0"
)

func newTestFetcher(t *testing.T, tm *talosv1alpha1.TalosMachine) *TalosMachineFetcher {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := talosv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("failed to build scheme: %v", err)
	}
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&talosv1alpha1.TalosMachine{}).
		WithObjects(tm).
		Build()
	return &TalosMachineFetcher{
		Client:   c,
		Recorder: events.NewFakeRecorder(10),
	}
}

func testMachine(state string, annotations map[string]string) *talosv1alpha1.TalosMachine {
	return &talosv1alpha1.TalosMachine{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "machine-a",
			Namespace:   testNamespace,
			Annotations: annotations,
		},
		Spec:   talosv1alpha1.TalosMachineSpec{Endpoint: "10.0.0.10", Version: testDesiredVersion},
		Status: talosv1alpha1.TalosMachineStatus{State: state},
	}
}

// TestUpdateResourceStatusMarksDrift covers the Available → Drifted transition
// and its guards: only Available machines are marked, and DryRun/Disable
// annotated machines are never written to.
func TestUpdateResourceStatusMarksDrift(t *testing.T) {
	key := types.NamespacedName{Namespace: testNamespace, Name: "machine-a"}
	drifted := MachineState{Version: testDesiredVersion, ConfigDiff: "some diff"}
	versionDrifted := MachineState{Version: "v1.8.0"}
	inSync := MachineState{Version: testDesiredVersion}

	tests := []struct {
		name      string
		machine   *talosv1alpha1.TalosMachine
		observed  MachineState
		wantState string
	}{
		{
			name:      "config diff marks Available machine as Drifted",
			machine:   testMachine(talosv1alpha1.StateAvailable, nil),
			observed:  drifted,
			wantState: talosv1alpha1.StateDrifted,
		},
		{
			name:      "version divergence marks Available machine as Drifted",
			machine:   testMachine(talosv1alpha1.StateAvailable, nil),
			observed:  versionDrifted,
			wantState: talosv1alpha1.StateDrifted,
		},
		{
			name:      "node in sync leaves state untouched",
			machine:   testMachine(talosv1alpha1.StateAvailable, nil),
			observed:  inSync,
			wantState: talosv1alpha1.StateAvailable,
		},
		{
			name:      "machine being converged is not stomped by a stale poll",
			machine:   testMachine(talosv1alpha1.StateInstalling, nil),
			observed:  drifted,
			wantState: talosv1alpha1.StateInstalling,
		},
		{
			name:      "already Drifted machine is not re-patched",
			machine:   testMachine(talosv1alpha1.StateDrifted, nil),
			observed:  drifted,
			wantState: talosv1alpha1.StateDrifted,
		},
		{
			name:      "DryRun machine is never written to",
			machine:   testMachine(talosv1alpha1.StateAvailable, map[string]string{talosv1alpha1.ReconcileModeAnnotation: "DryRun"}),
			observed:  drifted,
			wantState: talosv1alpha1.StateAvailable,
		},
		{
			name:      "Disabled machine is never written to",
			machine:   testMachine(talosv1alpha1.StateAvailable, map[string]string{talosv1alpha1.ReconcileModeAnnotation: "disable"}),
			observed:  drifted,
			wantState: talosv1alpha1.StateAvailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newTestFetcher(t, tt.machine)
			if err := f.UpdateResourceStatus(context.Background(), key, tt.observed); err != nil {
				t.Fatalf("UpdateResourceStatus returned error: %v", err)
			}
			var got talosv1alpha1.TalosMachine
			if err := f.Client.Get(context.Background(), key, &got); err != nil {
				t.Fatalf("failed to get machine: %v", err)
			}
			if got.Status.State != tt.wantState {
				t.Fatalf("expected state %q, got %q", tt.wantState, got.Status.State)
			}
		})
	}
}

// TestUpdateResourceStatusMissingMachine ensures a deleted machine does not
// surface an error on the poll path.
func TestUpdateResourceStatusMissingMachine(t *testing.T) {
	f := newTestFetcher(t, testMachine(talosv1alpha1.StateAvailable, nil))
	missing := types.NamespacedName{Namespace: testNamespace, Name: "gone"}
	if err := f.UpdateResourceStatus(context.Background(), missing, MachineState{ConfigDiff: "diff"}); err != nil {
		t.Fatalf("expected missing machine to be ignored, got: %v", err)
	}
}

// stubNodeFetcher replaces the call to the Talos node with a fixed answer.
type stubNodeFetcher struct {
	*TalosMachineFetcher
	state MachineState
}

func (f stubNodeFetcher) FetchExternalResource(context.Context, any) (any, error) {
	return f.state, nil
}

// TestExternalWatcherReportsDrift runs the fetcher and comparator in the real
// kube-external-watcher: a drifted node must be marked and enqueued.
func TestExternalWatcherReportsDrift(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tm := testMachine(talosv1alpha1.StateAvailable, nil)
	f := newTestFetcher(t, tm)
	w := externalwatcher.NewExternalWatcher(
		stubNodeFetcher{TalosMachineFetcher: f, state: MachineState{Version: "v1.8.0"}},
		externalwatcher.WithDefaultPollInterval(10*time.Millisecond),
		externalwatcher.WithComparator(MachineStateComparator{}),
	)
	queue := workqueue.NewTypedRateLimitingQueue(
		workqueue.DefaultTypedControllerRateLimiter[reconcile.Request]())
	defer queue.ShutDown()
	// Unblocks queue.Get if no drift is reported.
	timeout := time.AfterFunc(10*time.Second, queue.ShutDown)
	defer timeout.Stop()

	cfg := TalosMachineConfigExtractor(tm)
	key := types.NamespacedName{Namespace: tm.Namespace, Name: tm.Name}
	w.Register(key, cfg)
	if err := w.Start(ctx, queue); err != nil {
		t.Fatalf("failed to start watcher: %v", err)
	}

	req, shutdown := queue.Get()
	if shutdown {
		t.Fatal("timed out waiting for drift to enqueue a reconcile")
	}
	if req.NamespacedName != key {
		t.Errorf("expected request for %s, got %s", key, req.NamespacedName)
	}
	drift, ok := w.LastDrift(key)
	if !ok || drift.Diff != "version: desired v1.9.0, node reports v1.8.0" {
		t.Errorf("unexpected last drift: %+v (found: %t)", drift, ok)
	}
	got, err := f.get(ctx, key)
	if err != nil {
		t.Fatalf("failed to get machine: %v", err)
	}
	if got.Status.State != talosv1alpha1.StateDrifted {
		t.Errorf("expected state %s, got %s", talosv1alpha1.StateDrifted, got.Status.State)
	}
}
