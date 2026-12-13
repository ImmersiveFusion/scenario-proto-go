module github.com/ImmersiveFusion/scenario-proto-go

go 1.26.0

// buf v1.76.0 (make tools) needs go 1.26.7 or newer to build; CI reads this line.
toolchain go1.26.7

require (
	go.opentelemetry.io/proto/otlp v1.11.1
	go.yaml.in/yaml/v3 v3.0.6
	google.golang.org/protobuf v1.36.12
)

// v0.1.0 was tagged on the LICENSE-only commit, before the code landed, and the Go
// module proxy has cached it. It cannot be moved or deleted, so it is retracted.
retract v0.1.0 // tagged before the code landed
