//go:build !windows

package direct

import "time"

var epoch = time.Now()

func ticks() int64            { return time.Since(epoch).Nanoseconds() }
func seconds(n int64) float64 { return float64(max(1, n)) / 1e9 }
