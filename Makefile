.PHONY: build worker seed analyze clean \
        docker.up docker.down docker.ps docker.logs \
        infra.wait proof

# ---------------------------------------------------------------------------
# Go binaries
# ---------------------------------------------------------------------------

## Build all binaries
build:
	go build -o gocraft-proof .
	go build -o gocraft-seed ./seed
	go build -o gocraft-analyze ./analyze

## Start the worker (writes to result.txt)
## Set REDIS_MODE=sentinel when running inside devcontainer or with docker infra.
worker:
	go run . 2>&1 | tee worker.log

## Seed 1500 jobs (500 per queue)
seed:
	go run ./seed

## Analyze result.txt and print proof
analyze:
	go run ./analyze

# ---------------------------------------------------------------------------
# Docker / Redis Sentinel infra
# ---------------------------------------------------------------------------

## Start all Redis containers (master + replicas + sentinels) in the background
docker.up:
	docker compose up -d --wait
	@echo ""
	@echo "Redis Sentinel cluster is up:"
	@echo "  master     → localhost:6379"
	@echo "  sentinel-1 → localhost:26379"
	@echo "  sentinel-2 → localhost:26380"
	@echo "  sentinel-3 → localhost:26381"

## Stop & remove all Redis containers (data not persisted)
docker.down:
	docker compose down -v

## Show running container status
docker.ps:
	docker compose ps

## Tail logs from all Redis containers
docker.logs:
	docker compose logs -f

## Verify sentinel sees the master (quick sanity check)
docker.check:
	@echo "==> Sentinel 1 master info:"
	@docker exec redis-sentinel-1 redis-cli -p 26379 sentinel masters
	@echo ""
	@echo "==> Redis master role:"
	@docker exec redis-master redis-cli role

# ---------------------------------------------------------------------------
# Full proof run (uses Redis Sentinel via docker compose)
# ---------------------------------------------------------------------------

## One-shot: bring infra up → worker → seed → wait → analyze
proof:
	@$(MAKE) docker.up
	@echo ""
	@echo "==> Starting worker (sentinel mode) in background …"
	REDIS_MODE=sentinel \
	REDIS_SENTINEL_ADDRS=localhost:26379,localhost:26380,localhost:26381 \
	go run . > worker.log 2>&1 &
	@WORKER_PID=$$! ; \
	echo "Worker PID: $$WORKER_PID" ; \
	sleep 3 ; \
	echo "" ; \
	echo "==> Seeding 1500 jobs …" ; \
	REDIS_MODE=sentinel \
	REDIS_SENTINEL_ADDRS=localhost:26379,localhost:26380,localhost:26381 \
	go run ./seed ; \
	echo "" ; \
	echo "==> Waiting for jobs to drain (60 s) …" ; \
	sleep 60 ; \
	echo "" ; \
	echo "==> Stopping worker …" ; \
	kill $$WORKER_PID 2>/dev/null || true ; \
	sleep 1 ; \
	echo "" ; \
	echo "==> Analyzing results …" ; \
	go run ./analyze

# ---------------------------------------------------------------------------
# Cleanup
# ---------------------------------------------------------------------------

## Remove build artefacts and result files
clean:
	rm -f gocraft-proof gocraft-seed gocraft-analyze result.txt worker.log
