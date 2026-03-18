# kube-self-control
An AI-powered Kubernetes Operator designed to drastically reduce the cognitive load for Kubernetes cluster administrators by automating problem detection, root cause analysis, and incident resolution using Local LLMs.

## Description
The brutal truth is that managing Kubernetes clusters is overly complex, requires understanding endless layers of abstractions, and forces human operators to juggle too many tools and contexts, leading to burnout. The main purpose of this project is to **completely remove this immense cognitive load from people** and shift it onto an AI. This solution is designed to scale and target the hundreds of thousands of Kubernetes administrators and platform engineers globally, allowing them to focus on architecture and product features instead of 3 AM firefighting.

By natively integrating with local, specialized Large Language Models (LLMs) (e.g., via Ollama), `kube-self-control` continuously monitors cluster resources (like Pods), analyzes logs and events, generates concise diagnostic reports, and executes self-healing actions autonomously. 

### Can the model be trained by observing commands executed by admins?
**Yes.** One of the core future strategies of this project is observing the daily `kubectl` commands, debugging steps, and incident resolutions executed by human administrators in real-time. By logging these interactions, the data can be used to continuously fine-tune the LLM or build extensive vector-database libraries for Retrieval-Augmented Generation (RAG). This means the AI operator continuously learns your environment’s specific quirks, architectures, and the exact commands your team uses to fix recurring issues.

*Estimated Impact:* With an estimated 4-5 million cloud-native professionals globally and hundreds of thousands of dedicated Kubernetes administrators, an AI capable of handling just 50% of routine Tier-1/Tier-2 troubleshooting can collectively save millions of hours of human labor per year.

## Getting Started

### Prerequisites
- go version v1.24.6+
- docker version 17.03+.
- kubectl version v1.11.3+.
- Access to a Kubernetes v1.11.3+ cluster.

### To Deploy on the cluster
**Build and push your image to the location specified by `IMG`:**

```sh
make docker-build docker-push IMG=<some-registry>/kube-self-control:tag
```

**NOTE:** This image ought to be published in the personal registry you specified.
And it is required to have access to pull the image from the working environment.
Make sure you have the proper permission to the registry if the above commands don’t work.

**Install the CRDs into the cluster:**

```sh
make install
```

**Deploy the Manager to the cluster with the image specified by `IMG`:**

```sh
make deploy IMG=<some-registry>/kube-self-control:tag
```

> **NOTE**: If you encounter RBAC errors, you may need to grant yourself cluster-admin
privileges or be logged in as admin.

**Create instances of your solution**
You can apply the samples (examples) from the config/sample:

```sh
kubectl apply -k config/samples/
```

>**NOTE**: Ensure that the samples has default values to test it out.

### To Uninstall
**Delete the instances (CRs) from the cluster:**

```sh
kubectl delete -k config/samples/
```

**Delete the APIs(CRDs) from the cluster:**

```sh
make uninstall
```

**UnDeploy the controller from the cluster:**

```sh
make undeploy
```

## Project Distribution

Following the options to release and provide this solution to the users.

### By providing a bundle with all YAML files

1. Build the installer for the image built and published in the registry:

```sh
make build-installer IMG=<some-registry>/kube-self-control:tag
```

**NOTE:** The makefile target mentioned above generates an 'install.yaml'
file in the dist directory. This file contains all the resources built
with Kustomize, which are necessary to install this project without its
dependencies.

2. Using the installer

Users can just run 'kubectl apply -f <URL for YAML BUNDLE>' to install
the project, i.e.:

```sh
kubectl apply -f https://raw.githubusercontent.com/<org>/kube-self-control/<tag or branch>/dist/install.yaml
```

### By providing a Helm Chart

1. Build the chart using the optional helm plugin

```sh
kubebuilder edit --plugins=helm/v2-alpha
```

2. See that a chart was generated under 'dist/chart', and users
can obtain this solution from there.

**NOTE:** If you change the project, you need to update the Helm Chart
using the same command above to sync the latest changes. Furthermore,
if you create webhooks, you need to use the above command with
the '--force' flag and manually ensure that any custom configuration
previously added to 'dist/chart/values.yaml' or 'dist/chart/manager/manager.yaml'
is manually re-applied afterwards.

## Contributing
// TODO(user): Add detailed information on how you would like others to contribute to this project

**NOTE:** Run `make help` for more information on all potential `make` targets

More information can be found via the [Kubebuilder Documentation](https://book.kubebuilder.io/introduction.html)

## License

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

