# roamr — Go CLI + macOS menubar app.
# `make` with no target runs the default checks.

.DEFAULT_GOAL := check
.PHONY: check build test vet app install-app clean

## check: build, vet and test the Go code (what CI runs)
check: build vet test

## build: compile all Go packages
build:
	go build ./...

## test: run the Go test suite
test:
	go test ./...

## vet: run go vet
vet:
	go vet ./...

## app: build the macOS menubar app bundle (macos/Roamr.app)
app:
	bash macos/build.sh

## install-app: build the app and install it to /Applications
install-app:
	bash macos/install.sh

## clean: remove build artifacts
clean:
	rm -rf macos/Roamr.app
	go clean
