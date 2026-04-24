// Package redisconn builds a redigo pool that transparently supports
// both Redis Sentinel (HA) and plain direct connections.
//
// Configuration is controlled entirely through environment variables:
//
//	REDIS_MODE           sentinel | direct  (default: direct)
//	REDIS_SENTINEL_ADDRS comma-separated sentinel host:port list
//	                     (default: redis-sentinel-1:26379,
//	                               redis-sentinel-2:26379,
//	                               redis-sentinel-3:26379)
//	REDIS_SENTINEL_MASTER sentinel master name (default: mymaster)
//	REDIS_ADDR           host:port for direct mode (default: localhost:6379)
//	REDIS_POOL_MAX_ACTIVE maximum active connections (default: 100)
//	REDIS_POOL_MAX_IDLE   maximum idle connections  (default: 10)
package redisconn

import (
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/FZambia/sentinel"
	"github.com/gomodule/redigo/redis"
)

// New returns a ready-to-use *redis.Pool.
// Call this once at program startup and share the pool.
func New() *redis.Pool {
	mode := getenv("REDIS_MODE", "direct")

	switch strings.ToLower(mode) {
	case "sentinel":
		return newSentinelPool()
	default:
		return newDirectPool()
	}
}

// ---------------------------------------------------------------------------
// Sentinel pool
// ---------------------------------------------------------------------------

func newSentinelPool() *redis.Pool {
	addrs := strings.Split(
		getenv(
			"REDIS_SENTINEL_ADDRS",
			"redis-sentinel-1:26379,redis-sentinel-2:26379,redis-sentinel-3:26379",
		),
		",",
	)
	masterName := getenv("REDIS_SENTINEL_MASTER", "mymaster")

	log.Printf("[redis] mode=sentinel master=%s addrs=%v", masterName, addrs)

	sntnl := &sentinel.Sentinel{
		Addrs:      addrs,
		MasterName: masterName,
		Dial: func(addr string) (redis.Conn, error) {
			return redis.Dial(
				"tcp", addr,
				redis.DialConnectTimeout(5*time.Second),
				redis.DialReadTimeout(5*time.Second),
				redis.DialWriteTimeout(5*time.Second),
			)
		},
	}

	return &redis.Pool{
		MaxActive:   poolMaxActive(),
		MaxIdle:     poolMaxIdle(),
		Wait:        true,
		IdleTimeout: 240 * time.Second,
		Dial: func() (redis.Conn, error) {
			masterAddr, err := sntnl.MasterAddr()
			if err != nil {
				return nil, err
			}
			return redis.Dial(
				"tcp", masterAddr,
				redis.DialConnectTimeout(5*time.Second),
				redis.DialReadTimeout(30*time.Second),
				redis.DialWriteTimeout(30*time.Second),
			)
		},
		TestOnBorrow: func(c redis.Conn, t time.Time) error {
			if time.Since(t) < 10*time.Second {
				return nil
			}
			if !sentinel.TestRole(c, "master") {
				return errors.New("redis: role check failed — not master")
			}
			return nil
		},
	}
}

// ---------------------------------------------------------------------------
// Direct pool (plain TCP to a single Redis instance)
// ---------------------------------------------------------------------------

func newDirectPool() *redis.Pool {
	addr := getenv("REDIS_ADDR", "localhost:6379")
	log.Printf("[redis] mode=direct addr=%s", addr)

	return &redis.Pool{
		MaxActive:   poolMaxActive(),
		MaxIdle:     poolMaxIdle(),
		Wait:        true,
		IdleTimeout: 240 * time.Second,
		Dial: func() (redis.Conn, error) {
			return redis.Dial(
				"tcp", addr,
				redis.DialConnectTimeout(5*time.Second),
				redis.DialReadTimeout(30*time.Second),
				redis.DialWriteTimeout(30*time.Second),
			)
		},
		TestOnBorrow: func(c redis.Conn, t time.Time) error {
			if time.Since(t) < 10*time.Second {
				return nil
			}
			_, err := c.Do("PING")
			return err
		},
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func poolMaxActive() int {
	if v, err := strconv.Atoi(os.Getenv("REDIS_POOL_MAX_ACTIVE")); err == nil && v > 0 {
		return v
	}
	return 100
}

func poolMaxIdle() int {
	if v, err := strconv.Atoi(os.Getenv("REDIS_POOL_MAX_IDLE")); err == nil && v > 0 {
		return v
	}
	return 10
}
