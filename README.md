# gocraft/work Non-Blocking Queue Proof

This project serves as a proof of concept demonstrating that the [`gocraft/work`](https://github.com/gocraft/work) job processing library can run multiple queues concurrently without one queue blocking or starving the others, even when one queue has long-running jobs.

It implements three queues with the same maximum concurrency (20 workers each):
1. `index`: Simulates moderate work (50–300ms)
2. `reindex`: Simulates heavy, long-running work (200–600ms)
3. `audit`: Simulates lightweight work (10–100ms)

By feeding thousands of jobs into all three queues simultaneously, the system proves that the slow `reindex` jobs do not prevent the fast `audit` jobs from executing.

## Architecture

* **Worker (`main.go`)**: Initialises a single worker pool with 60 Go routines total (20 per job type) using `JobWithOptions` to isolate max concurrency per queue.
* **Seeder (`seed/main.go`)**: Injects 500 jobs into each of the 3 queues (1,500 total).
* **Analyzer (`analyze/main.go`)**: Parses the output log (`result.txt`) and proves non-blocking behaviour by mathematically verifying how many distinct overlapping time windows existed where *all three queues* were actively processing jobs at the exact same millisecond.
* **Infrastructure**: Comes with a fully configured Redis Sentinel cluster (1 Master, 2 Replicas, 3 Sentinels) via Docker Compose.

---

## Getting Started

### 1. Start the Redis Sentinel Cluster

To run the application, you first need to start the Redis infrastructure:

```bash
make docker.up
```

*This will spin up a highly available Redis Sentinel cluster in the background using Docker Compose.*

### 2. Run the Full Proof (Automated)

The easiest way to run the entire demonstration is to use the automated `proof` target. This spins up the worker in the background, seeds the jobs, waits for completion, safely shuts the worker down, and then runs the analyzer.

```bash
make proof
```

**Expected Output:**
You should see a summary showing per-queue statistics and a final success message indicating the queues ran sequentially:

```text
=======================================================
  gocraft/work — Non-Blocking Queue Proof
=======================================================

Total jobs processed: 1500

Queue           Count    AvgMs    MinMs    MaxMs                First job start                Last job finish
--------------------------------------------------------------------------------------------------------------
index             500      175       52      300                   16:47:05.105                   16:47:09.112
reindex           500      403      200      600                   16:47:05.105                   16:47:15.334
audit             500       54       10       99                   16:47:05.105                   16:47:06.502

=======================================================
  Concurrency Proof
=======================================================

✅ PROVED: All 3 queues ran concurrently at 847 distinct time points.
   First concurrent moment : 16:47:05.105
   Last concurrent moment  : 16:47:06.501

   This means none of the queues blocked the others.
```

### 3. Cleanup

When you are done testing, tear down the Redis containers:

```bash
make docker.down
```

---

## Running Manually

If you prefer to run the components independently (for example, in separate terminal tabs):

1. **Start the worker:**
   ```bash
   REDIS_MODE=sentinel make worker
   ```
   *(Keep this running. It will append results to `result.txt`)*

2. **Seed the jobs (in a new terminal):**
   ```bash
   REDIS_MODE=sentinel make seed
   ```

3. **Wait for jobs to drain** and press `Ctrl+C` in the worker terminal.

4. **Analyze the results:**
   ```bash
   make analyze
   ```

---

## Development / VS Code Devcontainer

This repository includes a full **Devcontainer configuration** for VS Code. 

If you open this folder in VS Code and click **Reopen in Container**, it will:
- Automatically spin up the Redis Sentinel infrastructure.
- Boot a Go 1.24 container that shares the same Docker network.
- Pre-configure all `REDIS_*` environment variables so that you don't need to specify `REDIS_MODE=sentinel` manually. You can simply run `go run .`, `make worker`, etc. directly inside the integrated terminal.
