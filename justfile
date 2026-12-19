# Run bootstrap
bootstrap:
    go run ./cmd/bootstrap

# Cleanup target directory
clean:
    rm -rf ./target/build ./target/log ./target/out ./target/src ./target/tmp ./target/root
