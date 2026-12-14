package memory

import (
	"testing"

	"github.com/Uuenu/Coin-Go/internal/storage/storagetest"
)

func TestContract(t *testing.T) { storagetest.Run(t, New()) }
