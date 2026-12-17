.PHONY: proto test

proto:
	protoc -I proto --go_out=. --go_opt=module=ticketera \
		--go-grpc_out=. --go-grpc_opt=module=ticketera proto/ticketera.proto

test: proto
	go test ./internal/inventory/... ./internal/platform/...
