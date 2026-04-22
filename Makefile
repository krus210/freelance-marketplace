.PHONY: proto build test run-local clean

proto:
	cd proto && buf generate

build: proto
	mkdir -p bin
	@for svc in api-gateway task-service matching-service worker-facade worker-profile \
		portfolio-service verification-service review-service skill-analyzer \
		geo-service config-service notification-service; do \
		echo "Building $$svc..."; \
		go build -o bin/$$svc ./services/$$svc; \
	done

test:
	go test ./...

run-local:
	@echo "Starting all services locally..."
	@echo "Make sure nats-server is running on port 4222"
	@for svc in worker-profile portfolio-service verification-service \
		config-service geo-service review-service skill-analyzer \
		worker-facade task-service matching-service notification-service api-gateway; do \
		echo "Starting $$svc..."; \
		./bin/$$svc & \
		sleep 0.5; \
	done
	@echo "All services started. Press Ctrl+C to stop."
	@wait

stop:
	@pkill -f "bin/(api-gateway|task-service|matching-service|worker-facade|worker-profile|portfolio-service|verification-service|review-service|skill-analyzer|geo-service|config-service|notification-service)" 2>/dev/null || true
	@echo "All services stopped."

clean:
	rm -rf bin/ gen/
