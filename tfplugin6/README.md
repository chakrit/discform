# tfplugin6

Generated protobuf stubs for the OpenTofu/Terraform plugin protocol v6.

These files are produced by `bin/gen-proto`. Run it once after cloning:

    ./bin/gen-proto

Requires `protoc`, `protoc-gen-go`, and `protoc-gen-go-grpc` on PATH.

The generated files (`tfplugin6.pb.go`, `tfplugin6_grpc.pb.go`) should be
committed to the repo so fresh clones don't need protoc to build.
