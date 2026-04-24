package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Entry represents one result-file row.
type Entry struct {
	Queue    string
	Start    time.Time
	Finish   time.Time
	Duration time.Duration
}

func parseTime(s string) (time.Time, error) {
	return time.Parse("2006-01-02 15:04:05.000", strings.TrimSpace(s))
}

func main() {
	const resultFile = "./result.txt"

	f, err := os.Open(resultFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot open %s: %v\n", resultFile, err)
		os.Exit(1)
	}
	defer f.Close()

	var entries []Entry
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		// Skip header and separator
		if lineNo <= 2 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		queue := fields[0]
		startStr := fields[3] + " " + fields[4]
		finishStr := fields[5] + " " + fields[6]

		start, err := parseTime(startStr)
		if err != nil {
			continue
		}
		finish, err := parseTime(finishStr)
		if err != nil {
			continue
		}
		entries = append(entries, Entry{
			Queue:    queue,
			Start:    start,
			Finish:   finish,
			Duration: finish.Sub(start),
		})
	}

	if len(entries) == 0 {
		fmt.Println("No entries found in result.txt")
		return
	}

	// --- Per-queue stats ---
	type Stats struct {
		Count   int
		TotalMs int64
		MinMs   int64
		MaxMs   int64
		First   time.Time
		Last    time.Time
	}

	qStats := map[string]*Stats{}
	for _, e := range entries {
		s, ok := qStats[e.Queue]
		if !ok {
			s = &Stats{MinMs: 1<<62 - 1}
			qStats[e.Queue] = s
		}
		ms := e.Duration.Milliseconds()
		s.Count++
		s.TotalMs += ms
		if ms < s.MinMs {
			s.MinMs = ms
		}
		if ms > s.MaxMs {
			s.MaxMs = ms
		}
		if s.First.IsZero() || e.Start.Before(s.First) {
			s.First = e.Start
		}
		if e.Finish.After(s.Last) {
			s.Last = e.Finish
		}
	}

	queues := []string{"index", "reindex", "audit"}

	fmt.Println("=======================================================")
	fmt.Println("  gocraft/work — Non-Blocking Queue Proof")
	fmt.Println("=======================================================")
	fmt.Printf("\nTotal jobs processed: %d\n\n", len(entries))

	fmt.Printf("%-12s %8s %8s %8s %8s %30s %30s\n",
		"Queue", "Count", "AvgMs", "MinMs", "MaxMs", "First job start", "Last job finish")
	fmt.Println(strings.Repeat("-", 110))
	for _, q := range queues {
		s := qStats[q]
		if s == nil {
			continue
		}
		avg := s.TotalMs / int64(s.Count)
		fmt.Printf("%-12s %8d %8d %8d %8d %30s %30s\n",
			q, s.Count, avg, s.MinMs, s.MaxMs,
			s.First.Format("15:04:05.000"),
			s.Last.Format("15:04:05.000"),
		)
	}

	// --- Prove non-blocking: find time windows where all 3 queues ran concurrently ---
	type Snapshot struct {
		T      time.Time
		Active map[string]int
	}
	type Event struct {
		T     time.Time
		Queue string
		Delta int // +1 start, -1 end
	}

	var events []Event
	for _, e := range entries {
		events = append(events, Event{e.Start, e.Queue, +1})
		events = append(events, Event{e.Finish, e.Queue, -1})
	}
	sort.Slice(events, func(i, j int) bool {
		return events[i].T.Before(events[j].T)
	})

	active := map[string]int{}
	concurrentWindows := 0
	var lastT time.Time
	var firstConcurrent, lastConcurrent time.Time

	for _, ev := range events {
		active[ev.Queue] += ev.Delta
		allRunning := true
		for _, q := range queues {
			if active[q] == 0 {
				allRunning = false
				break
			}
		}
		if allRunning {
			concurrentWindows++
			if firstConcurrent.IsZero() {
				firstConcurrent = ev.T
			}
			lastConcurrent = ev.T
		}
		lastT = ev.T
	}
	_ = lastT

	fmt.Println()
	fmt.Println("=======================================================")
	fmt.Println("  Concurrency Proof")
	fmt.Println("=======================================================")
	if concurrentWindows > 0 {
		fmt.Printf("\n✅ PROVED: All 3 queues ran concurrently at %d distinct time points.\n", concurrentWindows)
		fmt.Printf("   First concurrent moment : %s\n", firstConcurrent.Format("15:04:05.000"))
		fmt.Printf("   Last concurrent moment  : %s\n", lastConcurrent.Format("15:04:05.000"))
		fmt.Println("\n   This means none of the queues blocked the others.")
	} else {
		fmt.Println("\n❌ No concurrent window found — queues ran sequentially.")
	}
	fmt.Println()
}
