package main

import (
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/gocraft/work"

	"gocraft-non-blocking/internal/redisconn"
)

const namespace = "gocraft_proof"

func main() {
	const totalPerQueue = 15000 // 15 000 × 3 queues

	// Build Redis pool — honours REDIS_MODE env var.
	pool := redisconn.New()
	defer pool.Close()

	enqueuer := work.NewEnqueuer(namespace, pool)

	queues := []string{"reindex", "index", "audit"}

	log.Printf("Seeding %d jobs per queue (%d total)…", totalPerQueue, totalPerQueue*len(queues))

	for _, q := range queues {
		for i := 0; i < totalPerQueue; i++ {
			args := work.Q{
				"seq":     i,
				"payload": fmt.Sprintf("item-%d", rand.Intn(100000)),
				"ts":      time.Now().UnixMilli(),
			}
			_, err := enqueuer.Enqueue(q, args)
			if err != nil {
				log.Fatalf("enqueue %s #%d failed: %v", q, i, err)
			}
		}
		log.Printf("  ✔ enqueued %d jobs → queue=%s", totalPerQueue, q)
	}

	log.Println("Seed complete.")
}
