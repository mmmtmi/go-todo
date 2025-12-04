.PHONY: gen
gen:
	go generate ./...

.PHONY: tidy
tidy:
	go mod tidy
