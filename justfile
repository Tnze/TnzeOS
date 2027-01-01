# Run bootstrap
bootstrap:
    go run ./cmd/bootstrap

# Run go vet with the project's custom analyzers
vet:
    go build -o target/vet ./vet
    go vet ./...
    go vet -vettool=target/vet ./...

# Cleanup target directory
clean:
    # overlayfs leaves mode 0000 work dirs behind; only directories need fixing up
    -find ./target/tmp -type d -exec chmod u+rwx {} +
    rm -rf ./target/build ./target/log ./target/out ./target/src ./target/tmp ./target/root
