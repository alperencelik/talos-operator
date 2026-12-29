# Contributing

Thank you for your interest in contributing to the talos-operator!

You’ll need a Kubernetes cluster to run against. You can use [KIND](https://sigs.k8s.io/kind) to get a local cluster for testing, or run against a remote cluster. The project is using [Kubebuilder](https://github.com/kubernetes-sigs/kubebuilder) to generate the controller and CRDs. The controllers are located under `internal/controllers/` directory and the external packages such as `talos` is located under `pkg/` directory.

- To create a new controller you can use the following command:

```bash
kubebuilder create api --group talos --version v1alpha1 --kind TalosMachine
```

- Define the spec and status of your new kind in `api/v1alpha1/newkind_types.go` file.

- Define the controller logic in `internal/controllers/newkind_controller.go` file.

## Updating dependencies

`ui/backend` is a separate Go module that uses the root module through a `replace` directive. After you change dependencies in the root `go.mod`, run `go mod tidy` in both modules:

```bash
go mod tidy
(cd ui/backend && go mod tidy)
```

Commit `go.mod` and `go.sum` of both modules. If `ui/backend` is out of date, `make manifests` (and so `make test`) fails with `go: updates to go.mod needed`. The error is printed above the usage text of `controller-gen`.
