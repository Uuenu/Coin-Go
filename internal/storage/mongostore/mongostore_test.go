package mongostore

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Uuenu/Coin-Go/internal/storage/storagetest"
)

// Set COINGO_TEST_MONGO_URI (e.g. mongodb://localhost:27017) to run.
func TestContract(t *testing.T) {
	uri := os.Getenv("COINGO_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("COINGO_TEST_MONGO_URI not set")
	}
	ctx := context.Background()
	db := fmt.Sprintf("coingo_test_%d", time.Now().UnixNano())
	s, err := Open(ctx, uri, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = s.client.Database(db).Drop(ctx)
		_ = s.Close(ctx)
	})
	storagetest.Run(t, s)
}
