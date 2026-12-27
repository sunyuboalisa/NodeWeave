package direct

import (
	"context"
	"testing"
	"time"
)

func TestLightPing(t *testing.T) {
	e := &Engine{}
	e.Update("127.0.0.1", map[string]string{"127.0.0.2": "test"})
	defer e.Update("", nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if Ping(ctx, "127.0.0.2", "127.0.0.1") <= 0 || len(e.Snapshot().Jobs) != 0 {
		t.Fatal("ping failed or created a job")
	}
}
