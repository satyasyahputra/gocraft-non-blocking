package main

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gocraft/work"

	"gocraft-non-blocking/internal/redisconn"
)

// ----- Namespace -----
const namespace = "gocraft_proof"

// ----- Job names (same as queue names) -----
const (
	JobIndex   = "index"
	JobReindex = "reindex"
	JobAudit   = "audit"
)

// ----- Shared result file writer -----
type ResultLogger struct {
	mu   sync.Mutex
	file *os.File
}

func NewResultLogger(path string) (*ResultLogger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("%-12s %-10s %-10s %-26s %-26s %-12s\n",
		"Queue", "JobID", "WorkerID", "StartedAt", "FinishedAt", "DurationMs")
	f.WriteString(header)
	f.WriteString(fmt.Sprintf("%s\n", repeatChar('-', 100)))
	return &ResultLogger{file: f}, nil
}

func repeatChar(c rune, n int) string {
	b := make([]rune, n)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func (rl *ResultLogger) Log(queue, jobID, workerID string, start, finish time.Time) {
	duration := finish.Sub(start).Milliseconds()
	line := fmt.Sprintf("%-12s %-10s %-10s %-26s %-26s %-12d\n",
		queue, jobID, workerID,
		start.Format("2006-01-02 15:04:05.000"),
		finish.Format("2006-01-02 15:04:05.000"),
		duration,
	)
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.file.WriteString(line)
}

func (rl *ResultLogger) Close() {
	rl.file.Close()
}

// ----- Job context -----
type JobContext struct {
	logger *ResultLogger
}

// ----- Job handlers -----
func (c *JobContext) HandleIndex(job *work.Job) error {
	start := time.Now()
	jobID := job.ID
	workerID := fmt.Sprintf("w-%d", rand.Intn(20))

	// Simulate work: 50–300ms
	time.Sleep(time.Duration(50+rand.Intn(250)) * time.Millisecond)

	finish := time.Now()
	c.logger.Log(JobIndex, jobID, workerID, start, finish)
	log.Printf("[index]   job=%s duration=%dms", jobID, finish.Sub(start).Milliseconds())
	return nil
}

func (c *JobContext) HandleReindex(job *work.Job) error {
	start := time.Now()
	jobID := job.ID
	workerID := fmt.Sprintf("w-%d", rand.Intn(20))

	// Simulate heavier work: 200–600ms
	time.Sleep(time.Duration(200+rand.Intn(400)) * time.Millisecond)

	finish := time.Now()
	c.logger.Log(JobReindex, jobID, workerID, start, finish)
	log.Printf("[reindex] job=%s duration=%dms", jobID, finish.Sub(start).Milliseconds())
	return nil
}

func (c *JobContext) HandleAudit(job *work.Job) error {
	start := time.Now()
	jobID := job.ID
	workerID := fmt.Sprintf("w-%d", rand.Intn(20))

	// Simulate light work: 10–100ms
	time.Sleep(time.Duration(10+rand.Intn(90)) * time.Millisecond)

	finish := time.Now()
	c.logger.Log(JobAudit, jobID, workerID, start, finish)
	log.Printf("[audit]   job=%s duration=%dms", jobID, finish.Sub(start).Milliseconds())
	return nil
}

func main() {
	const resultFile = "result.txt"

	// Build Redis pool — honours REDIS_MODE env var.
	// Inside devcontainer set REDIS_MODE=sentinel; locally leave unset for direct.
	pool := redisconn.New()
	defer pool.Close()

	logger, err := NewResultLogger(resultFile)
	if err != nil {
		log.Fatalf("cannot open result file: %v", err)
	}
	defer logger.Close()

	log.Printf("Writing job results to %s", resultFile)

	ctx := &JobContext{logger: logger}

	const concurrency = 20

	indexPool := work.NewWorkerPool(JobContext{}, uint(concurrency), namespace, pool)
	indexPool.JobWithOptions(JobIndex, work.JobOptions{
		MaxConcurrency: uint(concurrency),
		Priority:       1,
	}, ctx.HandleIndex)

	reindexPool := work.NewWorkerPool(JobContext{}, uint(concurrency), namespace, pool)
	reindexPool.JobWithOptions(JobReindex, work.JobOptions{
		MaxConcurrency: uint(concurrency),
		Priority:       1,
	}, ctx.HandleReindex)

	auditPool := work.NewWorkerPool(JobContext{}, uint(concurrency), namespace, pool)
	auditPool.JobWithOptions(JobAudit, work.JobOptions{
		MaxConcurrency: uint(concurrency),
		Priority:       1,
	}, ctx.HandleAudit)

	indexPool.Start()
	reindexPool.Start()
	auditPool.Start()
	log.Println("Worker pools started — waiting for jobs (Ctrl+C to quit)")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down worker pools…")
	indexPool.Stop()
	reindexPool.Stop()
	auditPool.Stop()
	log.Printf("Done. Results written to %s", resultFile)
}
