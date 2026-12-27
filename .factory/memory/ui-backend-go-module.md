# `ui/backend` must be tidied after root dependency bumps

`ui/backend/go.mod` is a separate module that uses the root module through a
`replace`. If a change to the root `go.mod` raises a dependency they share (for
example controller-runtime), also run `go mod tidy` in `ui/backend`. Otherwise
`make test` fails in controller-gen with "updates to go.mod needed", and the
long usage text after it hides that line.
