/*
Copyright 2026.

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

package controller

import (
	"bytes"
	"context"

	"fmt"
	"io"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	aiv1alpha1 "github.com/me/kube-self-control/api/v1alpha1"
	"github.com/me/kube-self-control/internal/ai"
)

// ClusterObserverReconciler reconciles a ClusterObserver object
type ClusterObserverReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Clientset *kubernetes.Clientset // Needed for fetching Pod logs
}

// +kubebuilder:rbac:groups=ai.kube-self-control.local,resources=clusterobservers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=ai.kube-self-control.local,resources=clusterobservers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=ai.kube-self-control.local,resources=clusterobservers/finalizers,verbs=update
// +kubebuilder:rbac:groups=core,resources=pods;services;configmaps;secrets;events;namespaces,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=pods/log;pods/status,verbs=get;list;watch
// +kubebuilder:rbac:groups=apps,resources=deployments;statefulsets;daemonsets;replicasets,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *ClusterObserverReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch the ClusterObserver instance
	var observer aiv1alpha1.ClusterObserver
	if err := r.Get(ctx, req.NamespacedName, &observer); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil // Observer deleted
		}
		logger.Error(err, "Failed to get ClusterObserver")
		return ctrl.Result{}, err
	}

	// 1. Initialize the AI client based on the CRD spec
	if observer.Spec.AIEndpointURL == "" || observer.Spec.ModelName == "" {
		logger.Info("AIEndpointURL or ModelName not set in ClusterObserver spec. Pausing reconciliation.")
		return ctrl.Result{RequeueAfter: time.Minute * 1}, nil
	}
	aiClient := ai.NewClient(observer.Spec.AIEndpointURL, observer.Spec.ModelName)

	// 2. We will look for failing Pods across the namespaces defined (or all namespaces)
	var podList corev1.PodList
	listOpts := []client.ListOption{}

	// If the observer is tracking a specific namespace (for now we assume one mapping/req for simplicity of the cluster observer demo)
	// You could iterate through `TargetNamespaces` here. For this demo, let's scan all if empty.

	if err := r.List(ctx, &podList, listOpts...); err != nil {
		logger.Error(err, "Failed to list pods")
		return ctrl.Result{}, err
	}
	logger.Info("Listed pods", "count", len(podList.Items))

	for _, pod := range podList.Items {

		// Optional: Filter by TargetNamespaces defined in the CRD
		if len(observer.Spec.TargetNamespaces) > 0 {
			found := false
			for _, ns := range observer.Spec.TargetNamespaces {
				if pod.Namespace == ns {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		// 3. Detect CrashLoopBackOff, ImagePullBackOff, or ErrImagePull
		isFailing := false
		var failureReason string
		for _, containerStatus := range pod.Status.ContainerStatuses {
			if containerStatus.State.Waiting != nil {
				reason := containerStatus.State.Waiting.Reason
				if reason == "CrashLoopBackOff" || reason == "ImagePullBackOff" || reason == "ErrImagePull" || reason == "Error" {
					isFailing = true
					failureReason = reason
					break
				}
			}
			if containerStatus.State.Terminated != nil && containerStatus.State.Terminated.ExitCode != 0 {
				isFailing = true
				failureReason = fmt.Sprintf("TerminatedWithCode%d", containerStatus.State.Terminated.ExitCode)
				break
			}
		}

		if isFailing {
			logger.Info("Detected failing pod", "pod", pod.Name, "namespace", pod.Namespace, "reason", failureReason)

			// 4. Fetch the logs for the failing pod
			logs, err := r.getPodLogs(ctx, pod.Namespace, pod.Name)
			if err != nil {
				logger.Error(err, "Failed to fetch pod logs, proceeding with events instead", "pod", pod.Name)
				logs = "Logs unavailable due to error fetching them."
			}

			// Simple tail of logs to avoid overloading LLM context window
			if len(logs) > 2000 {
				logs = logs[len(logs)-2000:]
			}

			clusterState := fmt.Sprintf("Pod %s in namespace %s is failing with reason: %s. Current Phase: %s", pod.Name, pod.Namespace, failureReason, pod.Status.Phase)

			// 5. Send to AI
			logger.Info("Asking AI for diagnosis...")
			action, err := aiClient.DiagnoseAndAct(ctx, clusterState, logs)
			if err != nil {
				logger.Error(err, "Failed to get AI diagnosis")
				continue // Try next pod
			}

			logger.Info("🤖 AI Administrator Suggested Action",
				"reasoning", action.Reasoning,
				"action_type", action.ActionType,
				"target", action.ResourceName)

			// 6. Execute the AI's action
			if err := r.executeAction(ctx, action); err != nil {
				logger.Error(err, "Failed to execute AI action")
			} else {
				logger.Info("Successfully executed AI action")
			}
		}
	}

	// Reconcile periodically
	return ctrl.Result{RequeueAfter: time.Minute * 2}, nil
}

// getPodLogs retrieves the raw logs from the K8s API
func (r *ClusterObserverReconciler) getPodLogs(ctx context.Context, namespace, podName string) (string, error) {
	if r.Clientset == nil {
		return "", fmt.Errorf("kubernetes clientset is not initialized")
	}

	req := r.Clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{
		TailLines: func(i int64) *int64 { return &i }(50),
	})

	podLogs, err := req.Stream(ctx)
	if err != nil {
		return "", err
	}
	defer podLogs.Close()

	buf := new(bytes.Buffer)
	if _, err = io.Copy(buf, podLogs); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// executeAction matches the AI's intended action type and performs the K8s API call
func (r *ClusterObserverReconciler) executeAction(ctx context.Context, action *ai.Action) error {
	logger := log.FromContext(ctx)

	switch action.ActionType {
	case "DeletePod", "RestartPod", "RestartDeployment":
		logger.Info("Executing action", "type", action.ActionType, "resource", action.ResourceName)
		pod := &corev1.Pod{}
		pod.Name = action.ResourceName
		pod.Namespace = action.Namespace
		if err := r.Delete(ctx, pod); err != nil {
			if apierrors.IsNotFound(err) {
				logger.Info("Resource not found", "name", action.ResourceName)
				return nil
			}
			return err
		}
		return nil

	default:
		return fmt.Errorf("unsupported action type requested by AI: %s", action.ActionType)
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *ClusterObserverReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&aiv1alpha1.ClusterObserver{}).
		Named("clusterobserver").
		Complete(r)
}
